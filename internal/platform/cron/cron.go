// Package cron runs scheduled jobs: each job every interval, on the one replica that holds the job's lease.
//
// A Runner keeps a lease per job with package lease, named after the job. Each run gets a span of its own with its
// trace ID as request ID, a timeout and panic recovery. A lease is advisory: a run may overlap a run on a replica
// that has taken the lease over, so a job is idempotent and its writes are conditional.
package cron

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
)

// instrumentationName is the instrumentation scope of a Runner's spans and metrics.
const instrumentationName = "github.com/snykk/go-rest-boilerplate/internal/platform/cron"

// releaseTimeout bounds releasing a job's lease, which happens after Run's context has ended.
const releaseTimeout = 5 * time.Second

// The results of the metric cron_runs_total.
const (
	resultOK    = "ok"
	resultError = "error"
)

var (
	// errPanicked reports a run that panicked.
	errPanicked = errors.New("cron job panicked")
	// errLeaseLost is the cause that ends the run in progress of a job whose lease the runner lost.
	errLeaseLost = errors.New("cron lease lost")
)

// Job is work a Runner runs every interval.
type Job struct {
	// Name names the job, such as order.expire, and its lease, span, metric values and log records. It is unique
	// among the jobs of the Runners that share a holder.
	Name string
	// Every is the time between the starts of two runs on one replica. It counts from when that replica's Run
	// started, not from the job's last run: a replica that lives shorter than Every never starts one, and the first
	// run after the lease has moved comes sooner or later than Every. Keep it well under the time a replica lives;
	// work due once a day runs every hour and checks whether the day's work is done.
	Every time.Duration
	// Timeout bounds a run: the run's context ends Timeout after the run starts.
	Timeout time.Duration
	// Run does the job's work once and returns when its context ends. It is idempotent, and its writes are
	// conditional, so a run that overlaps another replica's changes nothing twice.
	Run func(ctx context.Context) error
}

// Runner runs jobs, each every interval while it holds the job's lease, as Run describes. Runners of the same jobs
// in several replicas, each with leases of its own holder, share them: a job runs on the replica holding its lease.
type Runner struct {
	leases *lease.Leases
	log    *slog.Logger
	tracer trace.Tracer
	runs   metric.Int64Counter
	jobs   []Job
}

// NewRunner returns a Runner of jobs that takes their leases from leases. It logs to log, traces each run with
// tracerProvider, and counts runs with meterProvider in the counter cron_runs_total, with the attributes job, the
// job's name, and result: ok for a run that returned nil, error for one that failed (see Run). Each job needs a
// name no other job has, a positive Every and Timeout, and a Run; NewRunner panics on any other job, a programming
// error.
func NewRunner(leases *lease.Leases, log *slog.Logger, tracerProvider trace.TracerProvider,
	meterProvider metric.MeterProvider, jobs ...Job) *Runner {
	names := map[string]bool{}
	for _, job := range jobs {
		if err := check(job, names); err != nil {
			panic(err)
		}
		names[job.Name] = true
	}

	runs, err := meterProvider.Meter(instrumentationName).Int64Counter("cron_runs_total",
		metric.WithDescription("Cron job runs, by job and result."),
		metric.WithUnit("{run}"))
	if err != nil {
		otel.Handle(err)
	}
	return &Runner{
		leases: leases,
		log:    log,
		tracer: tracerProvider.Tracer(instrumentationName),
		runs:   runs,
		jobs:   slices.Clone(jobs),
	}
}

// check returns why job cannot run, or nil; names holds the names of the jobs before it.
func check(job Job, names map[string]bool) error {
	switch {
	case job.Name == "":
		return errors.New("cron: a job has no name")
	case names[job.Name]:
		return fmt.Errorf("cron: two jobs are named %q", job.Name)
	case job.Every <= 0:
		return fmt.Errorf("cron: job %q: Every must be positive", job.Name)
	case job.Timeout <= 0:
		return fmt.Errorf("cron: job %q: Timeout must be positive", job.Name)
	case job.Run == nil:
		return fmt.Errorf("cron: job %q has no Run", job.Name)
	}
	return nil
}

// Run runs the jobs until ctx ends, then returns nil; it is a lifecycle component, called once. Each job has a
// goroutine of its own, which:
//
//   - acquires the job's lease when Run starts and every third of the leases' TTL after, giving an attempt up after
//     that third or once a lease held could have expired, and logs a lease it takes at INFO as "cron lease
//     acquired" and a failed attempt at WARN as "cron lease acquire failed", with the error and its error_stack;
//   - loses the lease when an attempt finds another holder, or when the TTL has passed since its last attempt that
//     succeeded, and logs that at WARN as "cron lease lost";
//   - every Every from when Run started, starts a run when it holds the lease, its last attempt that succeeded less
//     than the TTL ago, and no run of the job is in progress.
//
// A run has a span named "cron <job>", the root of a trace of its own, the span's trace ID as request ID
// (requestid.With), and a context that ends after the job's Timeout, when the lease is lost, or when ctx ends.
// A run that returns nil is counted as ok. One that returns an error, as one whose Timeout passed should, or panics
// is counted as error and logged at ERROR, as "cron job failed" with the error and its error_stack, or as "cron job
// panicked" with the panic and stack; the job runs again at the next interval. A run that ignores its context holds
// up the runs after it until it returns. A run that returns an error once the lease
// was lost or ctx ended is neither counted nor logged, apart from a panic. Every log record carries the job's name
// as job.
//
// Once ctx ends, Run waits for the runs in progress, releases the leases it holds, so other replicas take them at
// once, and returns nil. A release that fails is logged at WARN as "cron lease release failed"; that lease expires
// after the TTL. Without jobs, Run waits for ctx to end and returns nil.
func (r *Runner) Run(ctx context.Context) error {
	var keepers sync.WaitGroup
	for _, job := range r.jobs {
		keepers.Go(func() { r.keeperOf(job).keep(ctx) })
	}

	<-ctx.Done()
	keepers.Wait()
	return nil
}

// keeper is the state of a job's goroutine: the job's lease and its run in progress.
type keeper struct {
	runner *Runner
	job    Job
	ttl    time.Duration
	// held reports that the last attempt that succeeded, sent at acquired, took or renewed the lease with token.
	held     bool
	token    int64
	acquired time.Time
	// stale fires when a lease held could have expired: the TTL after acquired.
	stale *time.Timer
	// running is closed when the run in progress ends, and nil when no run is; stopRun ends that run's context.
	running chan struct{}
	stopRun context.CancelCauseFunc
}

// keeperOf returns the keeper of job, which does not hold its lease yet.
func (r *Runner) keeperOf(job Job) *keeper {
	return &keeper{
		runner: r,
		job:    job,
		ttl:    r.leases.TTL(),
	}
}

// keep acquires the job's lease and runs the job until ctx ends, as Run describes.
func (k *keeper) keep(ctx context.Context) {
	renew := time.NewTicker(k.ttl / 3)
	defer renew.Stop()
	every := time.NewTicker(k.job.Every)
	defer every.Stop()
	k.stale = time.NewTimer(k.ttl)
	k.stale.Stop()
	defer k.stale.Stop()

	k.acquire(ctx)
	for {
		select {
		case <-ctx.Done():
			k.stop(ctx)
			return
		case <-renew.C:
			k.acquire(ctx)
		case <-k.stale.C:
			k.lose(ctx)
		case <-every.C:
			k.start(ctx)
		case <-k.running:
			k.running, k.stopRun = nil, nil
		}
	}
}

// acquire takes or renews the job's lease, giving up after a third of the TTL, or sooner when a lease held could
// have expired by then. It loses the lease when another holder has it, or when it could have expired before or
// during a failed attempt, and logs a failure unless ctx has ended.
func (k *keeper) acquire(ctx context.Context) {
	if k.held && !k.holds() {
		k.lose(ctx)
	}

	deadline := time.Now().Add(k.ttl / 3)
	if expiry := k.acquired.Add(k.ttl); k.held && expiry.Before(deadline) {
		deadline = expiry
	}
	attempt, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	sent := time.Now()
	token, held, err := k.runner.leases.Acquire(attempt, k.job.Name)
	switch {
	case err != nil:
		if ctx.Err() != nil {
			return
		}
		k.runner.logFailure(ctx, slog.LevelWarn, "cron lease acquire failed", k.job, err)
		if !k.holds() {
			k.lose(ctx)
		}
	case !held:
		k.lose(ctx)
	default:
		if !k.held {
			k.runner.log.LogAttrs(ctx, slog.LevelInfo, "cron lease acquired", slog.String("job", k.job.Name))
		}
		k.held, k.token, k.acquired = true, token, sent
		k.stale.Reset(time.Until(sent.Add(k.ttl)))
	}
}

// holds reports whether the runner holds the job's lease: its last attempt that succeeded took or renewed it less
// than the TTL ago.
func (k *keeper) holds() bool {
	return k.held && time.Since(k.acquired) < k.ttl
}

// lose records that the runner no longer holds the job's lease, and ends the run in progress. It logs the loss of
// a lease the runner held.
func (k *keeper) lose(ctx context.Context) {
	k.stale.Stop()
	if !k.held {
		return
	}

	k.held = false
	k.runner.log.LogAttrs(ctx, slog.LevelWarn, "cron lease lost", slog.String("job", k.job.Name))
	if k.stopRun != nil {
		k.stopRun(errLeaseLost)
	}
}

// start starts a run of the job on a goroutine of its own, when the runner holds the job's lease and no run of the
// job is in progress.
func (k *keeper) start(ctx context.Context) {
	if k.running != nil || !k.holds() {
		return
	}

	runCtx, stop := context.WithCancelCause(ctx)
	running := make(chan struct{})
	k.running, k.stopRun = running, stop
	go func() {
		defer close(running)
		defer stop(nil)
		k.runner.run(runCtx, k.job)
	}()
}

// stop waits for the run in progress, whose context ends with ctx, then releases the job's lease when the runner
// holds it.
func (k *keeper) stop(ctx context.Context) {
	if k.running != nil {
		<-k.running
	}
	if !k.held {
		return
	}

	release, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if err := k.runner.leases.Release(release, k.job.Name, k.token); err != nil {
		k.runner.logFailure(release, slog.LevelWarn, "cron lease release failed", k.job, err)
	}
}

// run runs job once in a span of its own, and counts and logs the result, as Run describes. ctx ends when the
// runner ends the run.
func (r *Runner) run(ctx context.Context, job Job) {
	ctx, span := r.tracer.Start(ctx, "cron "+job.Name,
		trace.WithNewRoot(),
		trace.WithAttributes(attribute.String("cron.job", job.Name)))
	defer span.End()
	if traceID := span.SpanContext().TraceID(); traceID.IsValid() {
		ctx = requestid.With(ctx, traceID.String())
	}

	err := r.call(ctx, job)
	switch {
	case err == nil:
		r.count(ctx, job, resultOK)
	case ctx.Err() != nil:
		span.RecordError(err)
	default:
		r.count(ctx, job, resultError)
		span.RecordError(err)
		span.SetStatus(codes.Error, "run failed")
		if !errors.Is(err, errPanicked) {
			r.logFailure(ctx, slog.LevelError, "cron job failed", job, err)
		}
	}
}

// call runs job with a context that ends after its Timeout, and returns its error, or, when it panics, an error
// wrapping errPanicked once it has logged the panic.
func (r *Runner) call(ctx context.Context, job Job) (err error) {
	ctx, cancel := context.WithTimeout(ctx, job.Timeout)
	defer cancel()
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		r.log.LogAttrs(ctx, slog.LevelError, "cron job panicked", slog.String("job", job.Name),
			slog.Any("panic", recovered), slog.String("stack", string(debug.Stack())))
		err = fmt.Errorf("%w: %v", errPanicked, recovered)
	}()

	return job.Run(ctx)
}

// count adds a run of job with result to cron_runs_total.
func (r *Runner) count(ctx context.Context, job Job, result string) {
	r.runs.Add(ctx, 1, metric.WithAttributes(
		attribute.String("job", job.Name),
		attribute.String("result", result)))
}

// logFailure logs err at level with message and the job's name, adding error and, when err carries errstack
// frames, error_stack.
func (r *Runner) logFailure(ctx context.Context, level slog.Level, message string, job Job, err error) {
	attrs := []slog.Attr{
		slog.String("job", job.Name),
		slog.String("error", err.Error()),
	}
	if frames := errstack.Frames(err); frames != nil {
		attrs = append(attrs, slog.Any("error_stack", frames))
	}
	r.log.LogAttrs(ctx, level, message, attrs...)
}
