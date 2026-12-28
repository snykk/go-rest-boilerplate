//go:build integration

package main

import (
	"reflect"
	"strings"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const (
	firstDead  = "1700000000000-0"
	secondDead = "1700000000000-1"
)

// deadLetterFields are the fields a dead letter entry adds to the event's.
var deadLetterFields = []string{"error", "group", "consumer", "deliveries", "original_id"}

// eventFields returns the fields of the entry that carried the event eventID before it died.
func eventFields(eventID string) map[string]any {
	return map[string]any{
		"event_id":    eventID,
		"type":        "test.happened",
		"payload":     `{"n":1}`,
		"at":          "2026-12-10T09:00:00.123456789Z",
		"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
	}
}

// deadEntry returns the fields of a dead letter entry that holds the event eventID.
func deadEntry(eventID string) map[string]any {
	fields := eventFields(eventID)
	fields["error"] = "handler failed"
	fields["group"] = "billing"
	fields["consumer"] = "api-1"
	fields["deliveries"] = "5"
	fields["original_id"] = "1699999999999-0"
	return fields
}

// replayDead moves an entry of a stream's dead letter stream back to the stream as the original event, with the
// event's fields and none of those the dead letter added, deletes it from the dead letter stream, and returns the
// new entry's ID. An ID the dead letter stream does not hold, exactly, fails naming it and changes nothing.
func TestReplay(t *testing.T) {
	tCases := []struct {
		name      string
		entry     string
		wantMoved bool
	}{
		{
			name:      "a dead entry moves back to its stream as the original event and is deleted",
			entry:     firstDead,
			wantMoved: true,
		},
		{
			name:  "an unknown ID fails naming it and changes nothing",
			entry: "1700000000001-0",
		},
		{
			name:  "an ID that only begins an entry's ID fails naming it and changes nothing",
			entry: "1700000000000",
		},
		{
			name:  "an ID that is not a stream ID fails naming it and changes nothing",
			entry: "latest",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			client := testenv.Redis(t)
			events := map[string]string{
				firstDead:  "0193b0a0-0000-7000-8000-000000000001",
				secondDead: "0193b0a0-0000-7000-8000-000000000002",
			}
			for _, entryID := range []string{firstDead, secondDead} {
				if err := client.XAdd(t.Context(), &goredis.XAddArgs{
					Stream: "events.test.dead",
					ID:     entryID,
					Values: deadEntry(events[entryID]),
				}).Err(); err != nil {
					t.Fatalf("XAdd(%s) = %v", entryID, err)
				}
			}

			newID, err := replayDead(t.Context(), client, "events.test", tc.entry)

			replayed, rangeErr := client.XRange(t.Context(), "events.test", "-", "+").Result()
			if rangeErr != nil {
				t.Fatalf("XRange(events.test) = %v", rangeErr)
			}
			left, rangeErr := client.XRange(t.Context(), "events.test.dead", "-", "+").Result()
			if rangeErr != nil {
				t.Fatalf("XRange(events.test.dead) = %v", rangeErr)
			}
			if !tc.wantMoved {
				if err == nil || !strings.Contains(err.Error(), tc.entry) {
					t.Errorf("replayDead = %q, %v, want an error naming %s", newID, err, tc.entry)
				}
				if len(replayed) != 0 {
					t.Errorf("stream entries = %v, want none", replayed)
				}
				if len(left) != 2 {
					t.Errorf("dead letter entries = %v, want both kept", left)
				}
				return
			}
			if err != nil {
				t.Fatalf("replayDead = %v, want no error", err)
			}
			if len(replayed) != 1 || replayed[0].ID != newID {
				t.Fatalf("stream entries = %v, want one with ID %s", replayed, newID)
			}
			if want := eventFields(events[firstDead]); !reflect.DeepEqual(replayed[0].Values, want) {
				t.Errorf("replayed fields = %v, want the event's %v", replayed[0].Values, want)
			}
			for _, field := range deadLetterFields {
				if value, ok := replayed[0].Values[field]; ok {
					t.Errorf("replayed field %s = %v, want it absent", field, value)
				}
			}
			if len(left) != 1 || left[0].ID != secondDead {
				t.Errorf("dead letter entries = %v, want only %s", left, secondDead)
			}
		})
	}
}
