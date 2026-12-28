//go:build integration

package outbox_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const table = "test_outbox"

var baseTime = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC) // whole seconds: Postgres keeps microseconds

var errPublish = errors.New("stream down")

// tables returns the migration that creates table with the layout the package documents.
func tables() fstest.MapFS {
	return fstest.MapFS{
		"20261208000000_test_create_outbox.sql": &fstest.MapFile{Data: []byte(`-- +goose Up
CREATE TABLE test_outbox (
    id          uuid        PRIMARY KEY,
    type        text        NOT NULL,
    payload     jsonb       NOT NULL,
    traceparent text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL,
    sent_at     timestamptz,
    attempts    int         NOT NULL DEFAULT 0
);
CREATE INDEX test_outbox_created_at_idx ON test_outbox (created_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE test_outbox;
`)},
	}
}

// eventAt returns an event of type test.happened with a new ID and the payload {"n": n}, which happened at at. The
// payload is written as Postgres writes jsonb back, so an event read from the table equals the one appended.
func eventAt(n int, at time.Time) outbox.Event {
	return outbox.Event{
		ID:      id.New(),
		Type:    "test.happened",
		Payload: json.RawMessage(`{"n": ` + strconv.Itoa(n) + `}`),
		At:      at,
	}
}

// eventsFrom returns count events, numbered from 0, which happened a second apart from baseTime on. They are made
// newest first, so their IDs sort in the reverse order of their times.
func eventsFrom(count int) []outbox.Event {
	events := make([]outbox.Event, count)
	for n := count - 1; n >= 0; n-- {
		events[n] = eventAt(n, baseTime.Add(time.Duration(n)*time.Second))
	}
	return events
}

// tracedContext returns a context holding a recorded span, and the traceparent that span propagates.
func tracedContext(t *testing.T) (context.Context, string) {
	t.Helper()
	provider := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })

	ctx, span := provider.Tracer("outbox_test").Start(t.Context(), "change")
	t.Cleanup(func() { span.End() })
	spanContext := span.SpanContext()
	return ctx, "00-" + spanContext.TraceID().String() + "-" + spanContext.SpanID().String() + "-01"
}

// withTraceparent returns events, each with traceparent as its Traceparent.
func withTraceparent(events []outbox.Event, traceparent string) []outbox.Event {
	traced := make([]outbox.Event, len(events))
	for n, event := range events {
		event.Traceparent = traceparent
		traced[n] = event
	}
	return traced
}

// appendEvents appends events to table, in their order, in one transaction on pool that it commits.
func appendEvents(t *testing.T, ctx context.Context, pool *pgxpool.Pool, events ...outbox.Event) {
	t.Helper()
	transaction, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin = %v", err)
	}
	defer func() { _ = transaction.Rollback(ctx) }()

	for _, event := range events {
		if err := outbox.Append(ctx, transaction, table, event); err != nil {
			t.Fatalf("Append(%s) = %v", event.ID, err)
		}
	}

	if err := transaction.Commit(ctx); err != nil {
		t.Fatalf("Commit = %v", err)
	}
}

// row is a row of table as a test reads it.
type row struct {
	ID          string
	Type        string
	Payload     string
	Traceparent string
	CreatedAt   time.Time
	Sent        bool
	Attempts    int
}

// rows returns table's rows, oldest first, or nil when it holds none.
func rows(t *testing.T, pool *pgxpool.Pool) []row {
	t.Helper()
	result, err := pool.Query(t.Context(), `SELECT id::text, type, payload::text, traceparent, created_at,
		sent_at IS NOT NULL, attempts FROM test_outbox ORDER BY created_at, id`)
	if err != nil {
		t.Fatalf("select rows = %v", err)
	}
	defer result.Close()

	var stored []row
	for result.Next() {
		var r row
		if err := result.Scan(&r.ID, &r.Type, &r.Payload, &r.Traceparent, &r.CreatedAt, &r.Sent,
			&r.Attempts); err != nil {
			t.Fatalf("scan row = %v", err)
		}
		r.CreatedAt = r.CreatedAt.UTC()
		stored = append(stored, r)
	}
	if err := result.Err(); err != nil {
		t.Fatalf("read rows = %v", err)
	}
	return stored
}

// rowsOf returns the rows events are stored as, with traceparent: the first sent of them sent, and each with the
// attempts at its index.
func rowsOf(events []outbox.Event, traceparent string, sent int, attempts []int) []row {
	var stored []row
	for n, event := range events {
		stored = append(stored, row{
			ID:          event.ID,
			Type:        event.Type,
			Payload:     string(event.Payload),
			Traceparent: traceparent,
			CreatedAt:   event.At,
			Sent:        n < sent,
			Attempts:    attempts[n],
		})
	}
	return stored
}

// fixture is a relay over a new outbox table with a mock publisher. The relay logs JSON into logs and records
// its metrics into metrics.
type fixture struct {
	pool      *pgxpool.Pool
	publisher *MockPublisher
	logs      *bytes.Buffer
	metrics   *sdkmetric.ManualReader
	relay     *outbox.Relay
}

func newFixture(t *testing.T, cfg outbox.Config) *fixture {
	f := &fixture{
		pool:      testenv.Postgres(t, tables()),
		publisher: NewMockPublisher(gomock.NewController(t)),
		logs:      &bytes.Buffer{},
		metrics:   sdkmetric.NewManualReader(),
	}
	f.relay = outbox.NewRelay(f.pool, table, f.publisher, cfg, slog.New(slog.NewJSONHandler(f.logs, nil)),
		sdkmetric.NewMeterProvider(sdkmetric.WithReader(f.metrics)))
	return f
}

// configOf returns a relay configuration with batchSize, a poll interval of 20ms and a retention of a day.
func configOf(batchSize int) outbox.Config {
	return outbox.Config{
		PollInterval: 20 * time.Millisecond,
		BatchSize:    batchSize,
		Retention:    24 * time.Hour,
	}
}

// expectPublished expects the publisher to publish events in their order and succeed.
func (f *fixture) expectPublished(events ...outbox.Event) {
	calls := make([]any, 0, len(events))
	for _, event := range events {
		calls = append(calls, f.publisher.EXPECT().Publish(gomock.Any(), event).Return(nil))
	}
	gomock.InOrder(calls...)
}
