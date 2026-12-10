//go:build integration

package stream_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// deadFields are the fields a dead letter entry adds to the fields of the record it holds.
var deadFields = []string{"error", "group", "consumer", "deliveries", "original_id"}

// handledOf returns what the handler calls of group for event saw, by delivery, and fails the test when a call's
// record is not the published event, or names an entry of the stream that does not carry it.
func (f *fixture) handledOf(t *testing.T, calls []call, group string, event outbox.Event) []handled {
	t.Helper()
	var seen []handled
	for _, made := range calls {
		if made.group != group || made.record.Event.ID != event.ID {
			continue
		}
		if !reflect.DeepEqual(made.record.Event, inUTC(event)) {
			t.Errorf("record event = %+v, want %+v", made.record.Event, inUTC(event))
		}
		if carried := f.entry(t, made.record.EntryID).Values["event_id"]; carried != event.ID {
			t.Errorf("entry %s event_id = %v, want %s", made.record.EntryID, carried, event.ID)
		}
		seen = append(seen, handled{
			deliveries: made.record.Deliveries,
			ended:      made.ended,
		})
	}
	slices.SortFunc(seen, func(a, b handled) int { return int(a.deliveries - b.deliveries) })
	return seen
}

// checkTraces fails the test unless every consumer span continues the publisher's span, and every handler call
// ran in a consumer span with its trace ID as the request ID.
func (f *fixture) checkTraces(t *testing.T, calls []call) {
	t.Helper()
	spanIDs := map[string]bool{}
	for _, span := range f.consumerSpans() {
		spanIDs[span.SpanContext.SpanID().String()] = true
		if span.Name != "process "+name {
			t.Errorf("consumer span name = %q, want %q", span.Name, "process "+name)
		}
		if span.Parent.TraceID() != f.parent.TraceID() || span.Parent.SpanID() != f.parent.SpanID() {
			t.Errorf("consumer span parent = %s/%s, want the publisher's %s/%s", span.Parent.TraceID(),
				span.Parent.SpanID(), f.parent.TraceID(), f.parent.SpanID())
		}
	}

	for _, made := range calls {
		if !spanIDs[made.span.SpanID().String()] {
			t.Errorf("handler span = %s, want a consumer span", made.span.SpanID())
		}
		if made.span.TraceID() != f.parent.TraceID() {
			t.Errorf("handler trace ID = %s, want the publisher's %s", made.span.TraceID(), f.parent.TraceID())
		}
		if made.requestID != made.span.TraceID().String() {
			t.Errorf("requestid.From = %q, want the trace ID %s", made.requestID, made.span.TraceID())
		}
	}
}

// checkDead fails the test unless the dead letter stream holds want entries, each with the fields of the entry it
// names as original_id and the dead letter fields: wantError, group, a consumer of this host and wantDeliveries.
func (f *fixture) checkDead(t *testing.T, group string, want int64, wantError, wantDeliveries string) {
	t.Helper()
	dead := f.entries(t, stream.DeadLetter(name))
	if int64(len(dead)) != want {
		t.Fatalf("dead letter entries = %d, want %d", len(dead), want)
	}

	hostname, err := os.Hostname()
	if err != nil {
		t.Fatalf("Hostname = %v", err)
	}
	for _, entry := range dead {
		original := f.entry(t, entry.Values["original_id"].(string))
		kept := maps.Clone(entry.Values)
		for _, field := range deadFields {
			delete(kept, field)
		}
		if !reflect.DeepEqual(kept, original.Values) {
			t.Errorf("dead letter fields = %v, want the original's %v", kept, original.Values)
		}
		if entry.Values["error"] != wantError {
			t.Errorf("dead letter error = %v, want %q", entry.Values["error"], wantError)
		}
		if entry.Values["group"] != group {
			t.Errorf("dead letter group = %v, want %q", entry.Values["group"], group)
		}
		if consumer, _ := entry.Values["consumer"].(string); !strings.HasPrefix(consumer, hostname+"-") {
			t.Errorf("dead letter consumer = %q, want one starting with %q", consumer, hostname+"-")
		}
		if entry.Values["deliveries"] != wantDeliveries {
			t.Errorf("dead letter deliveries = %v, want %q", entry.Values["deliveries"], wantDeliveries)
		}
	}
}

// Consumer hands each record of its stream to its handler, in a span that continues the record's trace and with
// the trace ID as request ID, and acknowledges the record once the handler succeeds. A record whose handler
// fails, panics or outlasts HandlerTimeout stays pending and is delivered again after ClaimIdle, its Deliveries
// growing. One that fails on its MaxDeliveries-th delivery, that is delivered more often, or that does not carry
// an event is moved to the dead letter stream with its fields and the error, group, consumer, deliveries and
// original ID, and acknowledged. The consumers of one group share its records, and every group gets every
// record. Each record is counted by result, and each failure logged.
func TestConsumer(t *testing.T) {
	tCases := []struct {
		name               string
		groups             []string
		publish            func(t *testing.T, f *fixture) []outbox.Event
		behave             behaviour
		wantCalls          []handled
		wantShared         bool
		wantDeadLetters    int64
		wantDeadError      string
		wantDeadDeliveries string
		wantResults        map[string]int64
		wantLogs           map[string]int
	}{
		{
			name:        "a published event is handled once and acknowledged",
			groups:      []string{"billing"},
			publish:     publishing(1),
			behave:      succeed,
			wantCalls:   []handled{{deliveries: 1}},
			wantResults: map[string]int64{"stream_records_total ok": 1},
		},
		{
			name:    "a failing handler sees the record again until MaxDeliveries, then it is dead and acknowledged",
			groups:  []string{"billing"},
			publish: publishing(1),
			behave:  fail,
			wantCalls: []handled{
				{deliveries: 1},
				{deliveries: 2},
				{deliveries: 3},
			},
			wantDeadLetters:    1,
			wantDeadError:      "handler failed",
			wantDeadDeliveries: "3",
			wantResults: map[string]int64{
				"stream_records_total error": 3,
				"stream_dead_letters_total":  1,
			},
			wantLogs: map[string]int{
				"WARN stream record failed": 2,
				"ERROR stream record dead":  1,
			},
		},
		{
			name:        "two consumers in one group share records without a duplicate",
			groups:      []string{"billing", "billing"},
			publish:     publishing(10),
			behave:      succeedSlowly,
			wantCalls:   []handled{{deliveries: 1}},
			wantShared:  true,
			wantResults: map[string]int64{"stream_records_total ok": 10},
		},
		{
			name:        "two groups each get every record",
			groups:      []string{"billing", "shipping"},
			publish:     publishing(3),
			behave:      succeed,
			wantCalls:   []handled{{deliveries: 1}},
			wantResults: map[string]int64{"stream_records_total ok": 6},
		},
		{
			name:    "a panicking handler counts as a failure and its record is delivered again",
			groups:  []string{"billing"},
			publish: publishing(1),
			behave:  panicFirst,
			wantCalls: []handled{
				{deliveries: 1},
				{deliveries: 2},
			},
			wantResults: map[string]int64{
				"stream_records_total error": 1,
				"stream_records_total ok":    1,
			},
			wantLogs: map[string]int{"ERROR stream handler panicked": 1},
		},
		{
			name:    "a handler past HandlerTimeout sees its context end and its record is delivered again",
			groups:  []string{"billing"},
			publish: publishing(1),
			behave:  outlastFirst,
			wantCalls: []handled{
				{
					deliveries: 1,
					ended:      context.DeadlineExceeded,
				},
				{deliveries: 2},
			},
			wantResults: map[string]int64{
				"stream_records_total error": 1,
				"stream_records_total ok":    1,
			},
			wantLogs: map[string]int{"WARN stream record failed": 1},
		},
		{
			name:    "a handler that ignores its context past ClaimIdle is not handed its record again meanwhile",
			groups:  []string{"billing"},
			publish: publishing(1),
			behave:  ignoreContextFirst,
			wantCalls: []handled{
				{
					deliveries: 1,
					ended:      context.DeadlineExceeded,
				},
			},
			wantResults: map[string]int64{"stream_records_total ok": 1},
		},
		{
			name:               "a record that does not carry an event is dead at once without a handler call",
			groups:             []string{"billing"},
			publish:            addMalformed,
			behave:             succeed,
			wantDeadLetters:    1,
			wantDeadError:      "malformed stream record: no event_id",
			wantDeadDeliveries: "1",
			wantResults: map[string]int64{
				"stream_records_total error": 1,
				"stream_dead_letters_total":  1,
			},
			wantLogs: map[string]int{"ERROR stream record dead": 1},
		},
		{
			name:               "a record delivered more often than MaxDeliveries is dead without a handler call",
			groups:             []string{"billing"},
			publish:            addOverdelivered("billing"),
			behave:             succeed,
			wantDeadLetters:    1,
			wantDeadError:      "stream record delivered too often: delivery 4 of at most 3",
			wantDeadDeliveries: "4",
			wantResults: map[string]int64{
				"stream_records_total error": 1,
				"stream_dead_letters_total":  1,
			},
			wantLogs: map[string]int{"ERROR stream record dead": 1},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			events := tc.publish(t, f)
			consumers := make([]*stream.Consumer, len(tc.groups))
			for n, group := range tc.groups {
				consumers[n] = f.consumer(group, n, testConfig(), tc.behave)
			}
			groups := slices.Compact(slices.Sorted(slices.Values(tc.groups)))
			wantCalls := len(events) * len(groups) * len(tc.wantCalls)

			stop := f.start(t, consumers...)
			eventually(t, "every record handled or dead, and acknowledged", func() bool {
				dead := f.entries(t, stream.DeadLetter(name))
				if len(f.callsMade()) < wantCalls || int64(len(dead)) < tc.wantDeadLetters {
					return false
				}
				for _, group := range groups {
					if f.pending(t, group) != 0 {
						return false
					}
				}
				return true
			})
			stop()

			calls := f.callsMade()
			if len(calls) != wantCalls {
				t.Errorf("handler calls = %d, want %d", len(calls), wantCalls)
			}
			for _, group := range groups {
				for n, event := range events {
					if got := f.handledOf(t, calls, group, event); !reflect.DeepEqual(got, tc.wantCalls) {
						t.Errorf("calls for event %d in %s = %+v, want %+v", n, group, got, tc.wantCalls)
					}
				}
			}
			if tc.wantShared {
				for n := range consumers {
					if !slices.ContainsFunc(calls, func(made call) bool { return made.consumer == n }) {
						t.Errorf("consumer %d handled no record, want the group's records shared", n)
					}
				}
			}
			f.checkTraces(t, calls)
			f.checkDead(t, tc.groups[0], tc.wantDeadLetters, tc.wantDeadError, tc.wantDeadDeliveries)
			if got := f.collect(t); !maps.Equal(got, tc.wantResults) {
				t.Errorf("metrics = %v, want %v", got, tc.wantResults)
			}
			if got := f.logged(t); !maps.Equal(got, tc.wantLogs) {
				t.Errorf("logs = %v, want %v", got, tc.wantLogs)
			}
		})
	}
}

// Run returns nil once its context ends, after the handlers in hand have returned: their contexts end with Run's.
// A record whose handler then fails stays pending, without a log, a count or a dead letter, and its consumer stays
// in the group for another to claim it; a record whose handler still succeeds is acknowledged, and the consumer
// leaves the group.
func TestConsumerRunShutdown(t *testing.T) {
	tCases := []struct {
		name          string
		succeeds      bool
		wantPending   int64
		wantConsumers int
		wantResults   map[string]int64
	}{
		{
			name:          "a handler that fails with its context leaves its record pending",
			wantPending:   1,
			wantConsumers: 1,
		},
		{
			name:        "a handler that succeeds after the context ended has its record acknowledged",
			succeeds:    true,
			wantResults: map[string]int64{"stream_records_total ok": 1},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			cfg := testConfig()
			cfg.ClaimIdle = 10 * time.Second
			cfg.HandlerTimeout = 5 * time.Second
			cfg.Concurrency = 1
			started := make(chan struct{})
			consumer := f.consumer("billing", 0, cfg, func(ctx context.Context, _ stream.Record) error {
				close(started)
				<-ctx.Done()
				if tc.succeeds {
					return nil
				}
				return ctx.Err()
			})
			publishing(1)(t, f)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- consumer.Run(ctx) }()
			select {
			case <-started:
			case <-time.After(10 * time.Second):
				t.Fatal("the handler was not called within 10s")
			}

			cancel()

			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("Run = %v, want nil", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("Run did not return within 10s of its context ending")
			}
			calls := f.callsMade()
			if len(calls) != 1 || !errors.Is(calls[0].ended, context.Canceled) {
				t.Fatalf("handler calls when Run returned = %+v, want one whose context was cancelled", calls)
			}
			if got := f.pending(t, "billing"); got != tc.wantPending {
				t.Errorf("pending = %d, want %d", got, tc.wantPending)
			}
			if got := len(f.consumersIn(t, "billing")); got != tc.wantConsumers {
				t.Errorf("consumers in the group = %d, want %d", got, tc.wantConsumers)
			}
			if dead := f.entries(t, stream.DeadLetter(name)); len(dead) != 0 {
				t.Errorf("dead letter entries = %d, want 0", len(dead))
			}
			if got := f.collect(t); !maps.Equal(got, tc.wantResults) {
				t.Errorf("metrics = %v, want %v", got, tc.wantResults)
			}
			if got := f.logged(t); len(got) != 0 {
				t.Errorf("logs = %v, want none", got)
			}
		})
	}
}

// Run goes on while Redis fails: it logs each failed read at WARN with the stream, the group and the error, waits
// before it reads again, and returns nil once its context ends.
func TestConsumerRunRedisDown(t *testing.T) {
	f := newFixture(t)
	consumer := f.consumer("billing", 0, testConfig(), succeed)
	_ = f.client.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()

	eventually(t, "a failed read logged", func() bool { return len(f.records(t, "WARN", "stream read failed")) > 0 })
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not return within 1s of its context ending")
	}
	record := f.records(t, "WARN", "stream read failed")[0]
	if record["stream"] != name || record["group"] != "billing" {
		t.Errorf("stream read failed stream, group = %v, %v, want %s, billing", record["stream"], record["group"], name)
	}
	if message, _ := record["error"].(string); !strings.Contains(message, "redis: client is closed") {
		t.Errorf("stream read failed error = %q, want it to hold redis: client is closed", message)
	}
	if got := len(f.records(t, "WARN", "stream read failed")); got != 1 {
		t.Errorf("stream read failed records = %d, want 1: Run waits a second before it reads again", got)
	}
}
