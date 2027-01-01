//go:build integration

package stream_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const name = "events.test"

var (
	baseTime = time.Date(2026, 12, 10, 16, 0, 0, 123456789, time.FixedZone("WIB", 7*60*60))

	errHandler  = errors.New("handler failed")
	errNotEnded = errors.New("context did not end within 5s")
)

// testConfig returns a configuration with short waits, three deliveries and two records at once.
func testConfig() stream.Config {
	return stream.Config{
		MaxLen:         1000,
		ClaimIdle:      200 * time.Millisecond,
		MaxDeliveries:  3,
		Concurrency:    2,
		HandlerTimeout: 100 * time.Millisecond,
	}
}

// eventOf returns an event of type test.happened with a new ID and the payload {"n":n}, which happened n
// milliseconds after baseTime and belongs to the trace of traceparent.
func eventOf(n int, traceparent string) outbox.Event {
	return outbox.Event{
		ID:          id.New(),
		Type:        "test.happened",
		Payload:     json.RawMessage(`{"n":` + strconv.Itoa(n) + `}`),
		At:          baseTime.Add(time.Duration(n) * time.Millisecond),
		Traceparent: traceparent,
	}
}

// inUTC returns event with its time in UTC, as a consumer hands it on.
func inUTC(event outbox.Event) outbox.Event {
	event.At = event.At.UTC()
	return event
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

// syncBuffer collects the log records that the consumers' goroutines write while the test reads them.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns what was written so far.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// call is one call of a consumer's handler, as the fixture records it.
type call struct {
	group     string
	consumer  int
	record    stream.Record
	requestID string
	span      trace.SpanContext
	ended     error
}

// handled is what a test expects of one handler call for an event: the deliveries the record shows, and the
// error of the handler's context when the handler returns.
type handled struct {
	deliveries int64
	ended      error
}

// behaviour is what a test's handler does with a record once the fixture has recorded the call.
type behaviour func(ctx context.Context, record stream.Record) error

func succeed(context.Context, stream.Record) error { return nil }

func fail(context.Context, stream.Record) error { return errHandler }

// succeedSlowly succeeds after 20ms, so the consumers of a group each take some of a batch of records.
func succeedSlowly(context.Context, stream.Record) error {
	time.Sleep(20 * time.Millisecond)
	return nil
}

// panicFirst panics on a record's first delivery and succeeds on the next.
func panicFirst(_ context.Context, record stream.Record) error {
	if record.Deliveries == 1 {
		panic("boom")
	}
	return nil
}

// outlastFirst waits for its context to end on a record's first delivery and returns the context's error, and
// succeeds on the next.
func outlastFirst(ctx context.Context, record stream.Record) error {
	if record.Deliveries > 1 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5 * time.Second):
		return errNotEnded
	}
}

// ignoreContextFirst ignores its context on a record's first delivery, running three times ClaimIdle before it
// succeeds, and succeeds at once on the next.
func ignoreContextFirst(_ context.Context, record stream.Record) error {
	if record.Deliveries == 1 {
		time.Sleep(3 * testConfig().ClaimIdle)
	}
	return nil
}

// fixture is a test's Redis database, the publisher's span that the events it publishes carry, and the spans,
// metrics, logs and handler calls of the consumers it builds.
type fixture struct {
	client      *goredis.Client
	spans       *tracetest.InMemoryExporter
	traces      *sdktrace.TracerProvider
	metrics     *sdkmetric.ManualReader
	meters      *sdkmetric.MeterProvider
	logs        *syncBuffer
	parent      trace.SpanContext
	traceparent string

	mu    sync.Mutex
	calls []call
}

func newFixture(t *testing.T) *fixture {
	spans := tracetest.NewInMemoryExporter()
	traces := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	t.Cleanup(func() { _ = traces.Shutdown(context.Background()) })
	metrics := sdkmetric.NewManualReader()

	ctx, publish := traces.Tracer("stream_test").Start(t.Context(), "publish")
	publish.End()
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)

	return &fixture{
		client:      testenv.Redis(t),
		spans:       spans,
		traces:      traces,
		metrics:     metrics,
		meters:      sdkmetric.NewMeterProvider(sdkmetric.WithReader(metrics)),
		logs:        &syncBuffer{},
		parent:      publish.SpanContext(),
		traceparent: carrier.Get("traceparent"),
	}
}

// consumer returns a consumer of the stream name in group, with cfg, whose handler records each call as made by
// the consumer numbered index, then behaves as behave, changed by options.
func (f *fixture) consumer(group string, index int, cfg stream.Config, behave behaviour,
	options ...stream.Option) *stream.Consumer {
	return stream.NewConsumer(f.client, name, group, f.handler(group, index, behave), cfg,
		slog.New(slog.NewJSONHandler(f.logs, nil)), f.traces, f.meters, options...)
}

func (f *fixture) handler(group string, index int, behave behaviour) stream.Handler {
	return func(ctx context.Context, record stream.Record) error {
		made := call{
			group:     group,
			consumer:  index,
			record:    record,
			requestID: requestid.From(ctx),
			span:      trace.SpanContextFromContext(ctx),
		}
		defer func() {
			made.ended = ctx.Err()
			f.mu.Lock()
			f.calls = append(f.calls, made)
			f.mu.Unlock()
		}()
		return behave(ctx, record)
	}
}

// callsMade returns the handler calls recorded so far, in the order they returned.
func (f *fixture) callsMade() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

// start runs consumers until the returned stop is called, or the test ends. stop ends their context and fails
// the test unless each Run returns nil within ten seconds.
func (f *fixture) start(t *testing.T, consumers ...*stream.Consumer) (stop func()) {
	ctx, cancel := context.WithCancel(t.Context())
	results := make(chan error, len(consumers))
	for _, consumer := range consumers {
		go func() { results <- consumer.Run(ctx) }()
	}

	stop = sync.OnceFunc(func() {
		cancel()
		for range consumers {
			select {
			case err := <-results:
				if err != nil {
					t.Errorf("Run = %v, want nil", err)
				}
			case <-time.After(10 * time.Second):
				t.Errorf("Run did not return within 10s of its context ending")
				return
			}
		}
	})
	t.Cleanup(stop)
	return stop
}

// publishing returns a step that publishes count events carrying the fixture's traceparent, and returns them.
func publishing(count int) func(t *testing.T, f *fixture) []outbox.Event {
	return func(t *testing.T, f *fixture) []outbox.Event {
		t.Helper()
		publisher := stream.NewPublisher(f.client, testConfig().MaxLen).To(name)
		events := make([]outbox.Event, count)
		for n := range count {
			events[n] = eventOf(n, f.traceparent)
			if err := publisher.Publish(t.Context(), events[n]); err != nil {
				t.Fatalf("Publish = %v", err)
			}
		}
		return events
	}
}

// addMalformed adds an entry without an event ID to the stream, and returns no event.
func addMalformed(t *testing.T, f *fixture) []outbox.Event {
	t.Helper()
	if err := f.client.XAdd(t.Context(), &goredis.XAddArgs{
		Stream: name,
		Values: []string{"type", "test.happened", "payload", "{}", "traceparent", f.traceparent},
	}).Err(); err != nil {
		t.Fatalf("XAdd = %v", err)
	}
	return nil
}

// addOverdelivered returns a step that publishes an event and leaves it pending in group on a consumer named
// ghost, delivered as often as testConfig allows, so its next claim delivers it once more than allowed.
func addOverdelivered(group string) func(t *testing.T, f *fixture) []outbox.Event {
	return func(t *testing.T, f *fixture) []outbox.Event {
		t.Helper()
		events := publishing(1)(t, f)
		ctx := t.Context()
		if err := f.client.XGroupCreateMkStream(ctx, name, group, "0").Err(); err != nil {
			t.Fatalf("XGroupCreateMkStream = %v", err)
		}

		read, err := f.client.XReadGroup(ctx, &goredis.XReadGroupArgs{
			Group:    group,
			Consumer: "ghost",
			Streams:  []string{name, ">"},
			Count:    1,
			Block:    -1,
		}).Result()
		if err != nil || len(read) != 1 || len(read[0].Messages) != 1 {
			t.Fatalf("XReadGroup = %v, %v; want one entry", read, err)
		}
		if err := f.client.Do(ctx, "XCLAIM", name, group, "ghost", 0, read[0].Messages[0].ID,
			"RETRYCOUNT", testConfig().MaxDeliveries).Err(); err != nil {
			t.Fatalf("XCLAIM = %v", err)
		}
		return events
	}
}

// pending returns how many records of group are pending, or -1 when the group does not exist yet.
func (f *fixture) pending(t *testing.T, group string) int64 {
	t.Helper()
	summary, err := f.client.XPending(t.Context(), name, group).Result()
	if goredis.HasErrorPrefix(err, "NOGROUP") {
		return -1
	}
	if err != nil {
		t.Fatalf("XPending(%s) = %v", group, err)
	}
	return summary.Count
}

// consumersIn returns the names of the consumers of group.
func (f *fixture) consumersIn(t *testing.T, group string) []string {
	t.Helper()
	consumers, err := f.client.XInfoConsumers(t.Context(), name, group).Result()
	if err != nil {
		t.Fatalf("XInfoConsumers(%s) = %v", group, err)
	}
	names := make([]string, len(consumers))
	for n, consumer := range consumers {
		names[n] = consumer.Name
	}
	return names
}

// entries returns the entries of the stream key, oldest first.
func (f *fixture) entries(t *testing.T, key string) []goredis.XMessage {
	t.Helper()
	entries, err := f.client.XRange(t.Context(), key, "-", "+").Result()
	if err != nil {
		t.Fatalf("XRange(%s) = %v", key, err)
	}
	return entries
}

// entry returns the entry entryID of the stream name, failing the test when there is none.
func (f *fixture) entry(t *testing.T, entryID string) goredis.XMessage {
	t.Helper()
	entries, err := f.client.XRange(t.Context(), name, entryID, entryID).Result()
	if err != nil || len(entries) != 1 {
		t.Fatalf("XRange(%s, %s) = %v, %v; want one entry", name, entryID, entries, err)
	}
	return entries[0]
}

// consumerSpans returns the ended spans of kind consumer.
func (f *fixture) consumerSpans() []tracetest.SpanStub {
	var found []tracetest.SpanStub
	for _, span := range f.spans.GetSpans() {
		if span.SpanKind == trace.SpanKindConsumer {
			found = append(found, span)
		}
	}
	return found
}

// collect returns the sum of each counter the consumers recorded, by name and, for stream_records_total, by
// result, as "stream_records_total ok". It fails the test when a value lacks the attribute stream naming the
// test's stream, or the attribute group.
func (f *fixture) collect(t *testing.T) map[string]int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := f.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatalf("Collect = %v", err)
	}

	values := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, recorded := range scope.Metrics {
			sum, ok := recorded.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, point := range sum.DataPoints {
				if value, _ := point.Attributes.Value("stream"); value.AsString() != name {
					t.Errorf("%s attribute stream = %q, want %q", recorded.Name, value.AsString(), name)
				}
				if value, _ := point.Attributes.Value("group"); value.AsString() == "" {
					t.Errorf("%s attribute group = %q, want a group", recorded.Name, value.AsString())
				}
				key := recorded.Name
				if result, ok := point.Attributes.Value("result"); ok {
					key += " " + result.AsString()
				}
				values[key] += point.Value
			}
		}
	}
	return values
}

// records returns the log records at level with message, each with its attributes as JSON values.
func (f *fixture) records(t *testing.T, level, message string) []map[string]any {
	t.Helper()
	var found []map[string]any
	for line := range strings.Lines(f.logs.String()) {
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

// logged returns how many log records the consumers wrote, by level and message, as "WARN stream record failed".
func (f *fixture) logged(t *testing.T) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for line := range strings.Lines(f.logs.String()) {
		var record struct {
			Level string
			Msg   string
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		counts[record.Level+" "+record.Msg]++
	}
	return counts
}
