package stream

import (
	"context"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// Publisher adds events to Redis streams, each trimmed to about the same length. It is safe for concurrent use.
type Publisher struct {
	client *goredis.Client
	maxLen int64
}

// NewPublisher returns a Publisher that adds entries through client and trims each stream it adds to to about
// maxLen entries, which must be positive, as LoadConfig ensures for Config.MaxLen.
func NewPublisher(client *goredis.Client, maxLen int64) *Publisher {
	return &Publisher{
		client: client,
		maxLen: maxLen,
	}
}

// To returns the outbox.Publisher of the stream name, which adds each event to it as one entry with the fields
// event_id, type, payload, at and traceparent: the event's ID, type, payload and traceparent as they are, and its
// time in UTC in RFC 3339 with nanoseconds, such as 2026-12-10T09:00:00.123456789Z. Each add trims the stream's
// oldest entries beyond maxLen approximately (MAXLEN ~): Redis removes whole blocks of entries only, so the stream
// keeps at least maxLen of them, and at most a block more, a hundred by default. A failed add, including one cut
// short because ctx ended, is returned wrapped with errstack, and may have added the entry.
func (p *Publisher) To(name string) outbox.Publisher {
	return streamPublisher{
		client: p.client,
		maxLen: p.maxLen,
		name:   name,
	}
}

// streamPublisher adds events to one stream, as To describes.
type streamPublisher struct {
	client *goredis.Client
	maxLen int64
	name   string
}

// Publish adds event to the stream as one entry.
func (s streamPublisher) Publish(ctx context.Context, event outbox.Event) error {
	if err := s.client.XAdd(ctx, &goredis.XAddArgs{
		Stream: s.name,
		MaxLen: s.maxLen,
		Approx: true,
		Values: fieldsOf(event),
	}).Err(); err != nil {
		return errstack.Wrap(err, "add stream entry")
	}
	return nil
}
