//go:build integration

package cron_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const (
	jobName = "test.sweep"
	every   = 200 * time.Millisecond
)

var errNotEnded = errors.New("run context did not end within 10s")

// tables returns the migration that creates the table leases with the layout package lease documents.
func tables() fstest.MapFS {
	return fstest.MapFS{
		"20261210125934_platform_create_leases.sql": &fstest.MapFile{Data: []byte(`-- +goose Up
CREATE TABLE leases (
    name       text        PRIMARY KEY,
    holder     text        NOT NULL,
    token      bigint      NOT NULL,
    expires_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE leases;
`)},
	}
}

// run is one run of the test's job, as the fixture records it.
type run struct {
	runner    string
	started   time.Time
	finished  bool
	ended     error
	requestID string
	span      trace.SpanContext
}

// behaviour is what the test's job does on the n-th run of one runner, counted from 1.
type behaviour func(ctx context.Context, f *fixture, n int) error

// succeedThenWait returns a behaviour whose first count runs of a runner return nil, and whose later ones wait for
// their context to end.
func succeedThenWait(count int) behaviour {
	return func(ctx context.Context, _ *fixture, n int) error {
		if n <= count {
			return nil
		}
		return waitForEnd(ctx)
	}
}

// panicThenSucceed panics on a runner's first run, returns nil on its second, and waits for the context of later
// ones to end.
func panicThenSucceed(ctx context.Context, _ *fixture, n int) error {
	switch n {
	case 1:
		panic("boom")
	case 2:
		return nil
	}
	return waitForEnd(ctx)
}

// waitEach waits for the context of every run to end.
func waitEach(ctx context.Context, _ *fixture, _ int) error { return waitForEnd(ctx) }

// takeOverThenWait has another holder take the lease over on a runner's first run, then waits for the run's
// context to end, as it does on later runs.
func takeOverThenWait(ctx context.Context, f *fixture, n int) error {
	if n == 1 {
		if err := f.takeOver(ctx); err != nil {
			return err
		}
	}
	return waitForEnd(ctx)
}

// cutOffThenWait closes the pool of the runners' leases on a runner's first run, so it can no longer renew its
// lease, then waits for the run's context to end, as it does on later runs.
func cutOffThenWait(ctx context.Context, f *fixture, n int) error {
	if n == 1 {
		f.leasePool.Close()
	}
	return waitForEnd(ctx)
}

// waitForEnd waits up to 10s for ctx to end, then lingers 50ms, so a Run that did not wait for the run would
// return first, and returns ctx's error; errNotEnded when ctx did not end.
func waitForEnd(ctx context.Context) error {
	select {
	case <-ctx.Done():
		time.Sleep(50 * time.Millisecond)
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return errNotEnded
	}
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

// syncBuffer collects the log records that the runners' goroutines write while the test reads them.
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

// fixture is a test's database and job, and the runs, spans, metrics and logs of the runners it builds. Its
// runners take their leases with the TTL ttl on leasePool, a pool of their own that a behaviour may close; the
// test inspects and changes the leases on pool.
type fixture struct {
	pool      *pgxpool.Pool
	leasePool *pgxpool.Pool
	ttl       time.Duration
	timeout   time.Duration
	behave    behaviour
	spans     *tracetest.InMemoryExporter
	traces    *sdktrace.TracerProvider
	metrics   *sdkmetric.ManualReader
	meters    *sdkmetric.MeterProvider
	logs      *syncBuffer

	mu     sync.Mutex
	runs   []*run
	counts map[string]int
}

// newFixture returns a fixture whose job runs every 200ms with timeout and behaves as behave, under leases with
// the TTL ttl.
func newFixture(t *testing.T, ttl, timeout time.Duration, behave behaviour) *fixture {
	pool := testenv.Postgres(t, tables())
	leasePool, err := pgxpool.New(t.Context(), pool.Config().ConnString())
	if err != nil {
		t.Fatalf("pgxpool.New = %v", err)
	}
	t.Cleanup(leasePool.Close)

	spans := tracetest.NewInMemoryExporter()
	traces := sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans))
	t.Cleanup(func() { _ = traces.Shutdown(context.Background()) })
	metrics := sdkmetric.NewManualReader()

	return &fixture{
		pool:      pool,
		leasePool: leasePool,
		ttl:       ttl,
		timeout:   timeout,
		behave:    behave,
		spans:     spans,
		traces:    traces,
		metrics:   metrics,
		meters:    sdkmetric.NewMeterProvider(sdkmetric.WithReader(metrics)),
		logs:      &syncBuffer{},
		counts:    map[string]int{},
	}
}

// runner returns a runner of the test's job whose leases are those of holder.
func (f *fixture) runner(holder string) *cron.Runner {
	return cron.NewRunner(lease.New(f.leasePool, holder, f.ttl), slog.New(slog.NewJSONHandler(f.logs, nil)),
		f.traces, f.meters, cron.Job{
			Name:    jobName,
			Every:   every,
			Timeout: f.timeout,
			Run:     f.record(holder),
		})
}

// record returns the job's Run for the runner of holder: it records each run, then behaves as the fixture's
// behaviour.
func (f *fixture) record(holder string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		made, n := f.begin(ctx, holder)
		defer func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			made.finished = true
			made.ended = ctx.Err()
		}()
		return f.behave(ctx, f, n)
	}
}

// begin records the start of a run of holder's runner, and returns it with its number among that runner's runs.
func (f *fixture) begin(ctx context.Context, holder string) (*run, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts[holder]++
	made := &run{
		runner:    holder,
		started:   time.Now(),
		requestID: requestid.From(ctx),
		span:      trace.SpanContextFromContext(ctx),
	}
	f.runs = append(f.runs, made)
	return made, f.counts[holder]
}

// runsMade returns the runs recorded so far, in the order they started.
func (f *fixture) runsMade() []run {
	f.mu.Lock()
	defer f.mu.Unlock()
	runs := make([]run, len(f.runs))
	for n, made := range f.runs {
		runs[n] = *made
	}
	return runs
}

// start runs runners until the returned stop is called, or the test ends. stop ends their context and fails the
// test unless each Run returns nil within ten seconds.
func (f *fixture) start(t *testing.T, runners ...*cron.Runner) (stop func()) {
	ctx, cancel := context.WithCancel(t.Context())
	results := make(chan error, len(runners))
	for _, runner := range runners {
		go func() { results <- runner.Run(ctx) }()
	}

	stop = sync.OnceFunc(func() {
		cancel()
		for range runners {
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

// takeOver makes a holder named intruder take the job's lease for an hour, with a larger token, as a replica that
// found it expired would.
func (f *fixture) takeOver(ctx context.Context) error {
	tag, err := f.pool.Exec(ctx, "UPDATE leases SET holder = 'intruder', token = token + 1, "+
		"expires_at = now() + interval '1 hour' WHERE name = $1", jobName)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("no lease to take over")
	}
	return nil
}

// collect returns the sum of cron_runs_total by result. It fails the test when a value lacks the attribute job
// naming the test's job.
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
			if !ok || recorded.Name != "cron_runs_total" {
				continue
			}
			for _, point := range sum.DataPoints {
				if value, _ := point.Attributes.Value("job"); value.AsString() != jobName {
					t.Errorf("cron_runs_total attribute job = %q, want %q", value.AsString(), jobName)
				}
				result, _ := point.Attributes.Value("result")
				values[result.AsString()] += point.Value
			}
		}
	}
	return values
}

// records returns the runners' log records, each with its attributes as JSON values.
func (f *fixture) records(t *testing.T) []map[string]any {
	t.Helper()
	var found []map[string]any
	for line := range strings.Lines(f.logs.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		found = append(found, record)
	}
	return found
}

// logged returns how many log records the runners wrote, by level and message, as "WARN cron lease lost".
func (f *fixture) logged(t *testing.T) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for _, record := range f.records(t) {
		counts[record["level"].(string)+" "+record["msg"].(string)]++
	}
	return counts
}
