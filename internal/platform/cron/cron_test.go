package cron_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
)

// jobFixture returns a valid job.
func jobFixture() cron.Job {
	return cron.Job{
		Name:    "test.sweep",
		Every:   time.Minute,
		Timeout: 10 * time.Second,
		Run:     func(context.Context) error { return nil },
	}
}

// jobWith returns jobFixture changed by change.
func jobWith(change func(job *cron.Job)) cron.Job {
	job := jobFixture()
	change(&job)
	return job
}

// NewRunner accepts jobs with names of their own, a positive Every and Timeout and a Run, and panics on any other
// job.
func TestNewRunner(t *testing.T) {
	tCases := []struct {
		name      string
		jobs      []cron.Job
		wantPanic bool
	}{
		{
			name: "jobs with names of their own, positive durations and a Run are accepted",
			jobs: []cron.Job{
				jobFixture(),
				jobWith(func(job *cron.Job) { job.Name = "test.other" }),
			},
		},
		{
			name:      "a job without a name panics",
			jobs:      []cron.Job{jobWith(func(job *cron.Job) { job.Name = "" })},
			wantPanic: true,
		},
		{
			name:      "two jobs with one name panic",
			jobs:      []cron.Job{jobFixture(), jobFixture()},
			wantPanic: true,
		},
		{
			name:      "a job with an Every of zero panics",
			jobs:      []cron.Job{jobWith(func(job *cron.Job) { job.Every = 0 })},
			wantPanic: true,
		},
		{
			name:      "a job with a negative Timeout panics",
			jobs:      []cron.Job{jobWith(func(job *cron.Job) { job.Timeout = -time.Second })},
			wantPanic: true,
		},
		{
			name:      "a job without a Run panics",
			jobs:      []cron.Job{jobWith(func(job *cron.Job) { job.Run = nil })},
			wantPanic: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); (recovered != nil) != tc.wantPanic {
					t.Errorf("NewRunner panic = %v, want a panic: %t", recovered, tc.wantPanic)
				}
			}()

			cron.NewRunner(lease.New(nil, "holder", time.Second), slog.New(slog.DiscardHandler),
				tracenoop.NewTracerProvider(), metricnoop.NewMeterProvider(), tc.jobs...)
		})
	}
}

// Run without jobs runs until its context ends, as a lifecycle component must, since lifecycle.Run stops the
// process when a component returns, then returns nil.
func TestRunnerRunWithoutJobs(t *testing.T) {
	runner := cron.NewRunner(lease.New(nil, "holder", time.Second), slog.New(slog.DiscardHandler),
		tracenoop.NewTracerProvider(), metricnoop.NewMeterProvider())
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)

	go func() { result <- runner.Run(ctx) }()

	select {
	case err := <-result:
		t.Fatalf("Run = %v before its context ended, want it to run on", err)
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Errorf("Run = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Errorf("Run did not return within 1s of its context ending")
	}
}
