//go:build integration

package cron_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

// acquireFailed is the log record of a failed Acquire, whose count depends on the timing of a case.
const acquireFailed = "WARN cron lease acquire failed"

// scenario runs a test's runners, stopping each before it returns, and checks what only its case shows.
type scenario func(t *testing.T, f *fixture)

// runsOf returns a scenario that starts one runner and stops it once count runs have started.
func runsOf(count int) scenario {
	return func(t *testing.T, f *fixture) {
		stop := f.start(t, f.runner("a"))
		eventually(t, fmt.Sprintf("%d runs started", count), func() bool { return len(f.runsMade()) >= count })
		stop()
	}
}

// sharedByTwo starts two runners of the job together and stops them once 13 runs have started and the 2s from
// half an interval after the first run have passed. The runs that started in those 2s must number 10, ± one. The
// window's ends sit half an interval from the starts the interval schedules, so a run that starts up to 100ms
// later than the first run did still counts where it belongs; the ± one allows a tick that a loaded machine drops.
func sharedByTwo(t *testing.T, f *fixture) {
	stop := f.start(t, f.runner("a"), f.runner("b"))
	eventually(t, "13 runs started", func() bool { return len(f.runsMade()) >= 13 })
	from := f.runsMade()[0].started.Add(every / 2)
	to := from.Add(2 * time.Second)
	time.Sleep(time.Until(to))
	stop()

	runs := f.runsMade()
	inWindow := 0
	for _, made := range runs {
		if !made.started.Before(from) && made.started.Before(to) {
			inWindow++
		}
	}
	if inWindow < 9 || inWindow > 11 {
		t.Errorf("runs started in 2s = %d, want 10 ± 1", inWindow)
	}
}

// lostLease starts one runner, waits until it has logged the loss of its lease and then for three intervals, and
// stops it. Every run must have ended by then, before the runner stops.
func lostLease(t *testing.T, f *fixture) {
	stop := f.start(t, f.runner("a"))
	eventually(t, "the lease lost", func() bool { return f.logged(t)["WARN cron lease lost"] > 0 })
	time.Sleep(3 * every)

	for n, made := range f.runsMade() {
		if !made.finished {
			t.Errorf("run %d finished %s after the lease was lost = false, want true", n+1, 3*every)
		}
	}
	stop()
}

// handOver starts runner a and stops it once its second run has started; it then starts runner b, which must
// take the lease at once, far sooner than its TTL of 30s, and stops it once b's second run has started.
func handOver(t *testing.T, f *fixture) {
	stop := f.start(t, f.runner("a"))
	eventually(t, "two runs of a started", func() bool { return len(f.runsMade()) >= 2 })
	stop()

	began := time.Now()
	stop = f.start(t, f.runner("b"))
	eventually(t, "two runs of b started", func() bool { return len(f.runsMade()) >= 4 })
	stop()

	first := f.runsMade()[2]
	if first.runner != "b" {
		t.Fatalf("third run's runner = %s, want b", first.runner)
	}
	if wait := first.started.Sub(began); wait > 2*time.Second {
		t.Errorf("delay of b's first run = %s, want at most 2s", wait)
	}
}

// Run runs its job every Every on the one runner holding the job's lease, in a span "cron <job>" of its own with
// the trace ID as request ID and a context that ends after Timeout. A run that fails, panics or outlasts Timeout is
// logged and counted as an error, and the next interval runs. A runner that loses its lease, to another holder or
// because it cannot renew it within the TTL, ends its run in progress and runs the job no more. Run returns nil
// once its context ends, after the run in progress has ended, and releases the lease, so another runner takes it
// at once.
func TestRunner(t *testing.T) {
	tCases := []struct {
		name                string
		ttl                 time.Duration
		timeout             time.Duration
		behave              behaviour
		scenario            scenario
		wantEnded           []error
		wantResults         map[string]int64
		wantLogs            map[string]int
		wantAcquireFailures bool
	}{
		{
			name:        "two runners sharing a job run it once per interval between them, past the TTL",
			ttl:         1500 * time.Millisecond,
			timeout:     5 * time.Second,
			behave:      succeedThenWait(12),
			scenario:    sharedByTwo,
			wantEnded:   append(make([]error, 12), context.Canceled),
			wantResults: map[string]int64{"ok": 12},
			wantLogs:    map[string]int{"INFO cron lease acquired": 1},
		},
		{
			name:      "a panic is logged and counted as an error, and the next interval runs",
			ttl:       3 * time.Second,
			timeout:   5 * time.Second,
			behave:    panicThenSucceed,
			scenario:  runsOf(3),
			wantEnded: []error{nil, nil, context.Canceled},
			wantResults: map[string]int64{
				"error": 1,
				"ok":    1,
			},
			wantLogs: map[string]int{
				"INFO cron lease acquired": 1,
				"ERROR cron job panicked":  1,
			},
		},
		{
			name:        "a run past its Timeout sees its context end, and is logged and counted as an error",
			ttl:         3 * time.Second,
			timeout:     500 * time.Millisecond,
			behave:      waitEach,
			scenario:    runsOf(2),
			wantEnded:   []error{context.DeadlineExceeded, context.Canceled},
			wantResults: map[string]int64{"error": 1},
			wantLogs: map[string]int{
				"INFO cron lease acquired": 1,
				"ERROR cron job failed":    1,
			},
		},
		{
			name:      "a runner whose lease another holder takes ends its run and runs the job no more",
			ttl:       1500 * time.Millisecond,
			timeout:   5 * time.Second,
			behave:    takeOverThenWait,
			scenario:  lostLease,
			wantEnded: []error{context.Canceled},
			wantLogs: map[string]int{
				"INFO cron lease acquired": 1,
				"WARN cron lease lost":     1,
			},
		},
		{
			name:      "a runner that cannot renew its lease within the TTL ends its run and runs the job no more",
			ttl:       1500 * time.Millisecond,
			timeout:   5 * time.Second,
			behave:    cutOffThenWait,
			scenario:  lostLease,
			wantEnded: []error{context.Canceled},
			wantLogs: map[string]int{
				"INFO cron lease acquired": 1,
				"WARN cron lease lost":     1,
			},
			wantAcquireFailures: true,
		},
		{
			name:        "a stopped runner releases its lease, so another runner takes it at once",
			ttl:         30 * time.Second,
			timeout:     5 * time.Second,
			behave:      succeedThenWait(1),
			scenario:    handOver,
			wantEnded:   []error{nil, context.Canceled, nil, context.Canceled},
			wantResults: map[string]int64{"ok": 2},
			wantLogs:    map[string]int{"INFO cron lease acquired": 2},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, tc.ttl, tc.timeout, tc.behave)

			tc.scenario(t, f)

			runs := f.runsMade()
			ended := make([]error, len(runs))
			for n, made := range runs {
				if !made.finished {
					t.Errorf("run %d finished when Run returned = false, want true", n+1)
				}
				ended[n] = made.ended
			}
			if !slices.Equal(ended, tc.wantEnded) {
				t.Errorf("runs' context errors = %v, want %v", ended, tc.wantEnded)
			}
			f.checkTraces(t, runs)
			if got := f.collect(t); !maps.Equal(got, tc.wantResults) {
				t.Errorf("cron_runs_total = %v, want %v", got, tc.wantResults)
			}
			logged := f.logged(t)
			failures := logged[acquireFailed]
			delete(logged, acquireFailed)
			if !maps.Equal(logged, tc.wantLogs) {
				t.Errorf("logs = %v, want %v", logged, tc.wantLogs)
			}
			if (failures > 0) != tc.wantAcquireFailures {
				t.Errorf("%q records = %d, want more than 0: %t", acquireFailed, failures, tc.wantAcquireFailures)
			}
			f.checkRecords(t)
		})
	}
}

// checkTraces fails the test unless each run ran in a span of its own named "cron test.sweep", the root of a
// trace of its own, with the trace ID as request ID.
func (f *fixture) checkTraces(t *testing.T, runs []run) {
	t.Helper()
	spans := map[string]bool{}
	for _, span := range f.spans.GetSpans() {
		spans[span.SpanContext.SpanID().String()] = true
		if span.Name != "cron "+jobName {
			t.Errorf("span name = %q, want %q", span.Name, "cron "+jobName)
		}
		if span.Parent.IsValid() {
			t.Errorf("span parent = %s, want none", span.Parent.SpanID())
		}
	}

	traces := map[string]bool{}
	for n, made := range runs {
		if !spans[made.span.SpanID().String()] {
			t.Errorf("run %d span = %s, want a cron span", n+1, made.span.SpanID())
		}
		if made.requestID != made.span.TraceID().String() {
			t.Errorf("run %d requestid.From = %q, want the trace ID %s", n+1, made.requestID, made.span.TraceID())
		}
		if traces[made.span.TraceID().String()] {
			t.Errorf("run %d trace ID = %s, want one of its own", n+1, made.span.TraceID())
		}
		traces[made.span.TraceID().String()] = true
	}
}

// checkRecords fails the test unless every log record names the job, a panic's record carries the panic and a
// stack, and a failure's record carries the error.
func (f *fixture) checkRecords(t *testing.T) {
	t.Helper()
	for _, record := range f.records(t) {
		if record["job"] != jobName {
			t.Errorf("%q job = %v, want %q", record["msg"], record["job"], jobName)
		}
		switch record["msg"] {
		case "cron job panicked":
			if record["panic"] != "boom" || record["stack"] == "" || record["stack"] == nil {
				t.Errorf("panic record = %v, want panic boom and a stack", record)
			}
		case "cron job failed", "cron lease acquire failed":
			if record["error"] == "" || record["error"] == nil {
				t.Errorf("%q record = %v, want an error", record["msg"], record)
			}
		}
	}
}
