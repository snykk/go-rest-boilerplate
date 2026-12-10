//go:build integration

package outbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// collect returns the value of each metric f's relay recorded, by name, and fails the test when a value lacks the
// attribute table naming the relay's table.
func (f *fixture) collect(t *testing.T) map[string]int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := f.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatalf("Collect = %v", err)
	}

	values := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, recorded := range scope.Metrics {
			var points []metricdata.DataPoint[int64]
			switch series := recorded.Data.(type) {
			case metricdata.Sum[int64]:
				points = series.DataPoints
			case metricdata.Gauge[int64]:
				points = series.DataPoints
			}
			for _, point := range points {
				if value, _ := point.Attributes.Value("table"); value.AsString() != table {
					t.Errorf("%s attribute table = %q, want %q", recorded.Name, value.AsString(), table)
				}
				values[recorded.Name] += point.Value
			}
		}
	}
	return values
}

// sent reports whether the row of the event eventID is marked sent.
func sent(t *testing.T, pool *pgxpool.Pool, eventID string) bool {
	t.Helper()
	var isSent bool
	if err := pool.QueryRow(t.Context(), "SELECT sent_at IS NOT NULL FROM test_outbox WHERE id = $1",
		eventID).Scan(&isSent); err != nil {
		t.Fatalf("select sent_at = %v", err)
	}
	return isSent
}

// markSent marks the row of the event eventID as sent ago.
func markSent(t *testing.T, pool *pgxpool.Pool, eventID string, ago time.Duration) {
	t.Helper()
	if _, err := pool.Exec(t.Context(),
		"UPDATE test_outbox SET sent_at = now() - make_interval(secs => $2) WHERE id = $1",
		eventID, ago.Seconds()); err != nil {
		t.Fatalf("mark sent = %v", err)
	}
}

// start runs f's relay in a goroutine and returns the function that stops it: it ends Run's context and fails the
// test unless Run returns nil within five seconds. Calling stop again does nothing.
func (f *fixture) start(t *testing.T) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- f.relay.Run(ctx) }()

	return sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run = %v, want nil", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Run did not return within 5s of its context ending")
		}
	})
}

// eventually waits up to ten seconds for done to report true, and fails the test naming what when it never does.
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("%s: not within 10s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// records returns the records at level with message in logs, each with its attributes as JSON values.
func records(t *testing.T, logs, level, message string) []map[string]any {
	t.Helper()
	var found []map[string]any
	for line := range strings.Lines(logs) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		if record["level"] == level && record["msg"] == message {
			found = append(found, record)
		}
	}
	return found
}

// NewRelay returns a relay that counts the rows it publishes in outbox_published_total, with the attribute table.
// A row whose publish fails is not counted as published. Without Run, it reports no outbox_pending.
func TestNewRelay(t *testing.T) {
	f := newFixture(t, configOf(2))
	events := eventsFrom(3)
	appendEvents(t, t.Context(), f.pool, events...)
	f.expectPublished(events[:2]...)
	f.publisher.EXPECT().Publish(gomock.Any(), events[2]).Return(errPublish)

	if _, err := f.relay.PublishBatch(t.Context()); err != nil {
		t.Fatalf("PublishBatch = %v, want no error", err)
	}
	if _, err := f.relay.PublishBatch(t.Context()); !errors.Is(err, errPublish) {
		t.Fatalf("PublishBatch = %v, want %v", err, errPublish)
	}

	want := map[string]int64{"outbox_published_total": 2}
	if got := f.collect(t); !reflect.DeepEqual(got, want) {
		t.Errorf("metrics = %v, want %v", got, want)
	}
}

// PublishBatch publishes the oldest waiting rows, at most BatchSize of them, in the order they were created, and
// marks each sent; it returns how many it published. The first publish that fails ends the batch: that row's
// attempts grow by one, the rows after it are left as they were, and the next batch publishes them. A batch with
// nothing waiting publishes nothing.
func TestRelayPublishBatch(t *testing.T) {
	tCases := []struct {
		name         string
		batchSize    int
		failSecond   bool
		wantFirst    int
		wantErr      error
		wantAttempts []int
	}{
		{
			name:         "waiting rows are published oldest first and marked sent",
			batchSize:    10,
			wantFirst:    3,
			wantAttempts: []int{0, 0, 0},
		},
		{
			name:         "a batch publishes at most its size and the next batch the rest",
			batchSize:    2,
			wantFirst:    2,
			wantAttempts: []int{0, 0, 0},
		},
		{
			name:         "a failed publish ends the batch with an attempt counted and the next batch goes on from it",
			batchSize:    10,
			failSecond:   true,
			wantFirst:    1,
			wantErr:      errPublish,
			wantAttempts: []int{0, 1, 0},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, configOf(tc.batchSize))
			ctx, traceparent := tracedContext(t)
			events := eventsFrom(3)
			appendEvents(t, ctx, f.pool, events[2], events[0], events[1])
			published := withTraceparent(events, traceparent)
			f.expectPublished(published[:tc.wantFirst]...)
			if tc.failSecond {
				f.publisher.EXPECT().Publish(gomock.Any(), published[tc.wantFirst]).Return(errPublish)
			}

			count, err := f.relay.PublishBatch(t.Context())

			if count != tc.wantFirst || !errors.Is(err, tc.wantErr) {
				t.Fatalf("PublishBatch = %d, %v, want %d, %v", count, err, tc.wantFirst, tc.wantErr)
			}
			want := rowsOf(events, traceparent, tc.wantFirst, tc.wantAttempts)
			if got := rows(t, f.pool); !reflect.DeepEqual(got, want) {
				t.Errorf("rows after the first batch = %+v, want %+v", got, want)
			}

			f.expectPublished(published[tc.wantFirst:]...)
			count, err = f.relay.PublishBatch(t.Context())

			if wantNext := len(events) - tc.wantFirst; count != wantNext || err != nil {
				t.Fatalf("next PublishBatch = %d, %v, want %d, no error", count, err, wantNext)
			}
			want = rowsOf(events, traceparent, len(events), tc.wantAttempts)
			if got := rows(t, f.pool); !reflect.DeepEqual(got, want) {
				t.Errorf("rows after the next batch = %+v, want %+v", got, want)
			}
		})
	}
}

// PublishBatch on two relays of one table publishes every row once: a batch skips the rows another relay's batch
// holds instead of waiting for them.
func TestRelayPublishBatchConcurrent(t *testing.T) {
	type result struct {
		published int
		err       error
	}
	f := newFixture(t, configOf(2))
	events := eventsFrom(4)
	appendEvents(t, t.Context(), f.pool, events...)
	otherPublisher := NewMockPublisher(gomock.NewController(t))
	other := outbox.NewRelay(f.pool, table, otherPublisher, configOf(2), slog.New(slog.DiscardHandler),
		noop.NewMeterProvider())
	holding, release := make(chan struct{}), make(chan struct{})
	releaseFirst := sync.OnceFunc(func() { close(release) })
	defer releaseFirst()
	gomock.InOrder(
		f.publisher.EXPECT().Publish(gomock.Any(), events[0]).DoAndReturn(func(context.Context, outbox.Event) error {
			close(holding)
			<-release
			return nil
		}),
		f.publisher.EXPECT().Publish(gomock.Any(), events[1]).Return(nil),
	)
	gomock.InOrder(
		otherPublisher.EXPECT().Publish(gomock.Any(), events[2]).Return(nil),
		otherPublisher.EXPECT().Publish(gomock.Any(), events[3]).Return(nil),
	)

	first := make(chan result, 1)
	go func() {
		published, err := f.relay.PublishBatch(t.Context())
		first <- result{
			published: published,
			err:       err,
		}
	}()
	select {
	case <-holding:
	case <-time.After(10 * time.Second):
		t.Fatal("the first relay published nothing within 10s")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	published, err := other.PublishBatch(ctx)
	releaseFirst()

	if published != 2 || err != nil {
		t.Errorf("PublishBatch on the other relay = %d, %v, want 2, no error", published, err)
	}
	if got := <-first; got.published != 2 || got.err != nil {
		t.Errorf("PublishBatch on the first relay = %d, %v, want 2, no error", got.published, got.err)
	}
	want := rowsOf(events, "", len(events), []int{0, 0, 0, 0})
	if got := rows(t, f.pool); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
}

// Run purges the sent rows older than Retention when it starts, and never a waiting row, then publishes a batch
// every PollInterval. It logs a failed batch once at WARN, with the table, the error and its stack, goes on
// polling, and returns nil once its context ends.
func TestRelayRun(t *testing.T) {
	f := newFixture(t, configOf(10))
	now := time.Now().UTC().Truncate(time.Microsecond)
	oldSent := eventAt(1, now.Add(-72*time.Hour))
	recentSent := eventAt(2, now.Add(-71*time.Hour))
	waiting := eventAt(3, now.Add(-48*time.Hour))
	later := eventAt(4, now)
	appendEvents(t, t.Context(), f.pool, oldSent, recentSent, waiting)
	markSent(t, f.pool, oldSent.ID, 25*time.Hour)
	markSent(t, f.pool, recentSent.ID, 23*time.Hour)
	gomock.InOrder(
		f.publisher.EXPECT().Publish(gomock.Any(), waiting).Return(errPublish),
		f.publisher.EXPECT().Publish(gomock.Any(), waiting).Return(nil),
		f.publisher.EXPECT().Publish(gomock.Any(), later).Return(nil),
	)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- f.relay.Run(ctx) }()
	eventually(t, "the waiting row is published", func() bool { return sent(t, f.pool, waiting.ID) })
	appendEvents(t, t.Context(), f.pool, later)
	eventually(t, "the row appended later is published", func() bool { return sent(t, f.pool, later.ID) })
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return within 5s of its context ending")
	}

	want := rowsOf([]outbox.Event{recentSent, waiting, later}, "", 3, []int{0, 1, 0})
	if got := rows(t, f.pool); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
	failures := records(t, f.logs.String(), "WARN", "outbox batch failed")
	if len(failures) != 1 {
		t.Fatalf("outbox batch failed records = %d, want 1; logs:\n%s", len(failures), f.logs)
	}
	if got := failures[0]["table"]; got != table {
		t.Errorf("table = %v, want %s", got, table)
	}
	if got, _ := failures[0]["error"].(string); !strings.Contains(got, errPublish.Error()) {
		t.Errorf("error = %q, want it to contain %q", got, errPublish)
	}
	if got, _ := failures[0]["error_stack"].([]any); len(got) == 0 {
		t.Errorf("error_stack = %v, want frames", failures[0]["error_stack"])
	}
}

// Run recovers a panic in a batch, such as in the publisher, logs it once at ERROR with the table, the panic and
// the stack, and publishes the row in a later batch.
func TestRelayRunPanic(t *testing.T) {
	f := newFixture(t, configOf(10))
	event := eventAt(1, baseTime)
	appendEvents(t, t.Context(), f.pool, event)
	gomock.InOrder(
		f.publisher.EXPECT().Publish(gomock.Any(), event).DoAndReturn(func(context.Context, outbox.Event) error {
			panic("publisher bug")
		}),
		f.publisher.EXPECT().Publish(gomock.Any(), event).Return(nil),
	)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- f.relay.Run(ctx) }()
	eventually(t, "the row is published", func() bool { return sent(t, f.pool, event.ID) })
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return within 5s of its context ending")
	}

	want := rowsOf([]outbox.Event{event}, "", 1, []int{0})
	if got := rows(t, f.pool); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
	panics := records(t, f.logs.String(), "ERROR", "outbox batch panicked")
	if len(panics) != 1 {
		t.Fatalf("outbox batch panicked records = %d, want 1; logs:\n%s", len(panics), f.logs)
	}
	if got := panics[0]["table"]; got != table {
		t.Errorf("table = %v, want %s", got, table)
	}
	if got := panics[0]["panic"]; got != "publisher bug" {
		t.Errorf("panic = %v, want publisher bug", got)
	}
	if got, _ := panics[0]["stack"].(string); got == "" {
		t.Error("stack is empty, want the goroutine's stack")
	}
}

// Run reports the table's waiting rows in outbox_pending, with the attribute table, at each collection while it
// runs. A count that fails, such as on a closed pool, is skipped and the collection still succeeds with the other
// metrics. Once Run returns, collecting no longer counts the table's rows.
func TestRelayRunMetrics(t *testing.T) {
	tCases := []struct {
		name      string
		stopRun   bool
		closePool bool
		want      map[string]int64
	}{
		{
			name: "while Run runs the waiting rows are counted",
			want: map[string]int64{"outbox_published_total": 1, "outbox_pending": 2},
		},
		{
			name:      "a count that fails is skipped and the other metrics are still collected",
			closePool: true,
			want:      map[string]int64{"outbox_published_total": 1},
		},
		{
			name:    "once Run returns the waiting rows are no longer counted",
			stopRun: true,
			want:    map[string]int64{"outbox_published_total": 1},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, configOf(1))
			events := eventsFrom(3)
			appendEvents(t, t.Context(), f.pool, events...)
			f.expectPublished(events[0])
			if _, err := f.relay.PublishBatch(t.Context()); err != nil {
				t.Fatalf("PublishBatch = %v, want no error", err)
			}
			f.publisher.EXPECT().Publish(gomock.Any(), events[1]).Return(errPublish).AnyTimes()
			stop := f.start(t)
			defer stop()
			eventually(t, "outbox_pending is reported", func() bool { return f.collect(t)["outbox_pending"] == 2 })
			if tc.stopRun {
				stop()
			}
			if tc.closePool {
				f.pool.Close()
			}

			got := f.collect(t)

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("metrics = %v, want %v", got, tc.want)
			}
		})
	}
}
