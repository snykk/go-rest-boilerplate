package outbox

import (
	"context"
	"encoding/json"
	"time"
)

//go:generate go tool mockgen -source=event.go -destination=event_mock_test.go -package=outbox_test

// Event is one event a module publishes: what Append writes to an outbox table and what a Relay hands to a
// Publisher.
type Event struct {
	// ID identifies the event: a UUID, such as one id.New makes. Consumers record it to ignore a second delivery.
	ID string
	// Type names the event, such as order.placed.
	Type string
	// Payload is the event's body, a JSON value. A Relay hands on the value Postgres stored, which keeps the
	// meaning but not the spacing or key order.
	Payload json.RawMessage
	// At is when the event happened. A Relay publishes the events of a table in the order of At, which Postgres
	// keeps to the microsecond; it hands At on in UTC.
	At time.Time
	// Traceparent is the W3C traceparent of the trace the event belongs to, or empty. Append sets it from its
	// context, and a Relay hands the stored one on, so a consumer can continue the trace.
	Traceparent string
}

// Publisher hands an event to the transport that delivers it to consumers, such as a stream.
type Publisher interface {
	// Publish delivers event, or returns an error when it could not, including when ctx ends first. A Relay calls
	// it for one event at a time and calls it again for the same event after a failure, or after a batch that
	// could not commit, so the transport may receive an event twice.
	Publish(ctx context.Context, event Event) error
}
