//go:build integration

package outbox_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

// Append writes an event to the outbox table in the caller's transaction, waiting to be published, with the
// traceparent of its context's span; it ignores the event's own Traceparent. The row is kept only when the
// transaction commits. An event with an empty ID or type, or a payload that is not valid JSON, is refused with
// ErrInvalidEvent before anything is written, and the transaction goes on.
func TestAppend(t *testing.T) {
	event := eventAt(1, baseTime)
	withEvent := func(change func(event *outbox.Event)) outbox.Event {
		changed := event
		change(&changed)
		return changed
	}
	tCases := []struct {
		name     string
		event    outbox.Event
		traced   bool
		rollback bool
		wantErr  error
		wantRow  bool
	}{
		{
			name:    "an event appended in a committed transaction waits with its context's traceparent",
			event:   event,
			traced:  true,
			wantRow: true,
		},
		{
			name:    "an event appended without a span waits with an empty traceparent",
			event:   event,
			wantRow: true,
		},
		{
			name:    "the event's own traceparent is replaced by its context's",
			event:   withEvent(func(event *outbox.Event) { event.Traceparent = "00-not-the-context-01" }),
			traced:  true,
			wantRow: true,
		},
		{
			name:     "an event appended in a rolled-back transaction is gone",
			event:    event,
			traced:   true,
			rollback: true,
		},
		{
			name:    "an event without an ID is refused",
			event:   withEvent(func(event *outbox.Event) { event.ID = "" }),
			wantErr: outbox.ErrInvalidEvent,
		},
		{
			name:    "an event without a type is refused",
			event:   withEvent(func(event *outbox.Event) { event.Type = "" }),
			wantErr: outbox.ErrInvalidEvent,
		},
		{
			name:    "a payload that is not JSON is refused",
			event:   withEvent(func(event *outbox.Event) { event.Payload = json.RawMessage(`{"n":`) }),
			wantErr: outbox.ErrInvalidEvent,
		},
		{
			name:    "an empty payload is refused",
			event:   withEvent(func(event *outbox.Event) { event.Payload = nil }),
			wantErr: outbox.ErrInvalidEvent,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			pool := testenv.Postgres(t, tables())
			ctx, traceparent := t.Context(), ""
			if tc.traced {
				ctx, traceparent = tracedContext(t)
			}
			transaction, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("Begin = %v", err)
			}
			defer func() { _ = transaction.Rollback(ctx) }()

			err = outbox.Append(ctx, transaction, table, tc.event)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Append = %v, want %v", err, tc.wantErr)
			}
			end := transaction.Commit
			if tc.rollback {
				end = transaction.Rollback
			}
			if err := end(ctx); err != nil {
				t.Fatalf("end the transaction = %v", err)
			}
			var want []row
			if tc.wantRow {
				want = rowsOf([]outbox.Event{tc.event}, traceparent, 0, []int{0})
			}
			if got := rows(t, pool); !reflect.DeepEqual(got, want) {
				t.Errorf("rows = %+v, want %+v", got, want)
			}
		})
	}
}
