//go:build integration

package stream_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// hooked is a call of a dead letter hook: the deliveries of the record it got and the text of the cause.
type hooked struct {
	deliveries int64
	cause      string
}

// hook is a dead letter hook that records its calls and then behaves as behave does for the nth, from 1.
type hook struct {
	t      *testing.T
	f      *fixture
	behave func(n int) error

	mu    sync.Mutex
	calls []hooked
}

func (h *hook) call(ctx context.Context, record stream.Record, cause error) error {
	if dead := h.f.entries(h.t, stream.DeadLetter(name)); len(dead) != 0 {
		h.t.Errorf("dead letters at the hook's call = %d, want none yet", len(dead))
	}
	if got, want := requestid.From(ctx), h.f.parent.TraceID().String(); got != want {
		h.t.Errorf("the hook's request ID = %q, want the trace ID %q", got, want)
	}
	if _, ok := ctx.Deadline(); !ok || ctx.Err() != nil {
		h.t.Errorf("the hook's context has a deadline: %t, error %v, want a deadline and nil", ok, ctx.Err())
	}

	h.mu.Lock()
	h.calls = append(h.calls, hooked{deliveries: record.Deliveries, cause: cause.Error()})
	n := len(h.calls)
	h.mu.Unlock()
	return h.behave(n)
}

func (h *hook) made() []hooked {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.calls)
}

// A Consumer tells its dead letter hook of each record it gives up, before it moves the record. While the hook fails the
// record stays pending, and is given up again without a handler call. An entry that carries no event is no record to
// tell of.
func TestConsumerDeadLetterHook(t *testing.T) {
	errHook := errors.New("hook failed")
	succeed := func(int) error { return nil }
	tooOften := hooked{deliveries: 4, cause: "stream record delivered too often: delivery 4 of at most 3"}
	tCases := []struct {
		name         string
		publish      func(t *testing.T, f *fixture) []outbox.Event
		hook         func(n int) error
		wantHandled  int
		wantHooked   []hooked
		wantDeadText string // the error of the dead letter
		wantLogs     map[string]int
	}{
		{
			name:         "a record that keeps failing",
			publish:      publishing(1),
			hook:         succeed,
			wantHandled:  3,
			wantHooked:   []hooked{{deliveries: 3, cause: "handler failed"}},
			wantDeadText: "handler failed",
			wantLogs: map[string]int{
				"WARN stream record failed": 2,
				"ERROR stream record dead":  1,
			},
		},
		{
			name:         "a record delivered too often",
			publish:      addOverdelivered("billing"),
			hook:         succeed,
			wantHooked:   []hooked{tooOften},
			wantDeadText: tooOften.cause,
			wantLogs:     map[string]int{"ERROR stream record dead": 1},
		},
		{
			name:    "a hook that fails the first time",
			publish: publishing(1),
			hook: func(n int) error {
				if n == 1 {
					return errHook
				}
				return nil
			},
			wantHandled:  3,
			wantHooked:   []hooked{{deliveries: 3, cause: "handler failed"}, tooOften},
			wantDeadText: tooOften.cause,
			wantLogs: map[string]int{
				"WARN stream record failed":           2,
				"WARN stream dead letter hook failed": 1,
				"ERROR stream record dead":            1,
			},
		},
		{
			name:    "a hook that panics the first time",
			publish: publishing(1),
			hook: func(n int) error {
				if n == 1 {
					panic("boom")
				}
				return nil
			},
			wantHandled:  3,
			wantHooked:   []hooked{{deliveries: 3, cause: "handler failed"}, tooOften},
			wantDeadText: tooOften.cause,
			wantLogs: map[string]int{
				"WARN stream record failed":              2,
				"ERROR stream dead letter hook panicked": 1,
				"ERROR stream record dead":               1,
			},
		},
		{
			name:         "an entry that carries no event",
			publish:      addMalformed,
			hook:         succeed,
			wantDeadText: "malformed stream record: no event_id",
			wantLogs:     map[string]int{"ERROR stream record dead": 1},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			h := &hook{t: t, f: f, behave: tc.hook}
			tc.publish(t, f)

			stop := f.start(t, f.consumer("billing", 0, testConfig(), fail, stream.WithDeadLetterHook(h.call)))
			eventually(t, "the record dead and acknowledged", func() bool {
				return len(f.entries(t, stream.DeadLetter(name))) == 1 && f.pending(t, "billing") == 0
			})
			stop()

			if got := h.made(); !slices.Equal(got, tc.wantHooked) {
				t.Errorf("hook calls = %+v, want %+v", got, tc.wantHooked)
			}
			if got := len(f.callsMade()); got != tc.wantHandled {
				t.Errorf("handler calls = %d, want %d", got, tc.wantHandled)
			}
			if got := f.entries(t, stream.DeadLetter(name))[0].Values["error"]; got != tc.wantDeadText {
				t.Errorf("dead letter error = %v, want %q", got, tc.wantDeadText)
			}
			if got := f.logged(t); !maps.Equal(got, tc.wantLogs) {
				t.Errorf("logs = %v, want %v", got, tc.wantLogs)
			}
			for _, record := range f.records(t, "WARN", "stream dead letter hook failed") {
				if cause, _ := record["cause"].(string); !strings.Contains(cause, "handler failed") || record["error"] != errHook.Error() {
					t.Errorf("record = %v, want the hook's error and the cause", record)
				}
			}
		})
	}
}
