package stream_test

import (
	"reflect"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// DeadLetter names a stream's dead letter stream after it, with the suffix .dead.
func TestDeadLetter(t *testing.T) {
	if got := stream.DeadLetter("events.order"); got != "events.order.dead" {
		t.Errorf("DeadLetter(events.order) = %q, want events.order.dead", got)
	}
}

// OriginalFields returns a dead letter entry's fields without error, group, consumer, deliveries and original_id,
// and leaves the entry as it was.
func TestOriginalFields(t *testing.T) {
	event := map[string]any{
		"event_id":    "0193b0a0-0000-7000-8000-000000000001",
		"type":        "order.placed",
		"payload":     `{"n":1}`,
		"at":          "2026-12-10T09:00:00Z",
		"traceparent": "",
	}
	tCases := []struct {
		name string
		dead map[string]any
		want map[string]any
	}{
		{
			name: "the dead letter fields are left out",
			dead: map[string]any{
				"event_id":    "0193b0a0-0000-7000-8000-000000000001",
				"type":        "order.placed",
				"payload":     `{"n":1}`,
				"at":          "2026-12-10T09:00:00Z",
				"traceparent": "",
				"error":       "handler failed",
				"group":       "inventory",
				"consumer":    "api-1",
				"deliveries":  "5",
				"original_id": "1699999999999-0",
			},
			want: event,
		},
		{
			name: "an entry without dead letter fields keeps them all",
			dead: event,
			want: event,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			dead := goredis.XMessage{
				ID:     "1700000000000-0",
				Values: tc.dead,
			}
			kept := len(tc.dead)

			got := stream.OriginalFields(dead)

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("OriginalFields = %v, want %v", got, tc.want)
			}
			if len(dead.Values) != kept {
				t.Errorf("dead entry fields after OriginalFields = %d, want %d", len(dead.Values), kept)
			}
		})
	}
}
