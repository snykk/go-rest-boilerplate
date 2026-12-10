//go:build integration

package stream_test

import (
	"errors"
	"reflect"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

// Publisher.To adds each event to its stream as one entry with the fields event_id, type, payload, at (RFC 3339 in
// UTC, to the nanosecond) and traceparent, and trims the stream to about MaxLen entries: never fewer, and less
// than one block of entries more. A failed add is returned.
func TestPublisher(t *testing.T) {
	tCases := []struct {
		name       string
		maxLen     int64
		events     int
		closed     bool
		wantErr    error
		wantMinLen int64
		wantMaxLen int64
		wantAt     string
	}{
		{
			name:       "an event is added with its fields",
			maxLen:     100,
			events:     1,
			wantMinLen: 1,
			wantMaxLen: 1,
			wantAt:     "2026-12-10T09:00:00.123456789Z",
		},
		{
			name:       "the stream is trimmed near MaxLen",
			maxLen:     100,
			events:     600,
			wantMinLen: 100,
			wantMaxLen: 199,
			wantAt:     "2026-12-10T09:00:00.722456789Z",
		},
		{
			name:    "a failed add is returned",
			maxLen:  100,
			events:  1,
			closed:  true,
			wantErr: goredis.ErrClosed,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			client := testenv.Redis(t)
			publisher := stream.NewPublisher(client, tc.maxLen).To(name)
			if tc.closed {
				_ = client.Close()
			}

			var last outbox.Event
			for n := range tc.events {
				last = eventOf(n, traceparent)
				if err := publisher.Publish(t.Context(), last); !errors.Is(err, tc.wantErr) {
					t.Fatalf("Publish = %v, want %v", err, tc.wantErr)
				}
			}

			if tc.wantErr != nil {
				return
			}
			length, err := client.XLen(t.Context(), name).Result()
			if err != nil {
				t.Fatalf("XLen = %v", err)
			}
			if length < tc.wantMinLen || length > tc.wantMaxLen {
				t.Errorf("XLen = %d, want %d to %d", length, tc.wantMinLen, tc.wantMaxLen)
			}
			newest, err := client.XRevRangeN(t.Context(), name, "+", "-", 1).Result()
			if err != nil || len(newest) != 1 {
				t.Fatalf("XRevRangeN = %v, %v; want one entry", newest, err)
			}
			want := map[string]any{
				"event_id":    last.ID,
				"type":        "test.happened",
				"payload":     string(last.Payload),
				"at":          tc.wantAt,
				"traceparent": traceparent,
			}
			if !reflect.DeepEqual(newest[0].Values, want) {
				t.Errorf("newest entry = %v, want %v", newest[0].Values, want)
			}
		})
	}
}
