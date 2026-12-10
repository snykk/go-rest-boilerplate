package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// The fields of an entry that carries an event.
const (
	fieldEventID     = "event_id"
	fieldType        = "type"
	fieldPayload     = "payload"
	fieldAt          = "at"
	fieldTraceparent = "traceparent"
)

// errMalformed reports an entry that does not carry an event as a Publisher adds it.
var errMalformed = errors.New("malformed stream record")

// Record is an entry of a stream, as a Consumer hands it to its Handler.
type Record struct {
	// EntryID is the entry's ID in its stream, such as 1765357200000-0.
	EntryID string
	// Event is the event the entry carries, with At in UTC.
	Event outbox.Event
	// Deliveries counts the times the entry has been delivered to the consumers of the group, this delivery
	// included: 1 the first time.
	Deliveries int64
}

// Handler handles one record for a Consumer. It returns nil once the record's effect is done, and an error to
// have the record delivered again. It may see a record again, so its effect must be idempotent. ctx carries the
// record's span, which continues the trace of the event's traceparent, and the span's trace ID as request ID; it
// ends after Config.HandlerTimeout, or when the Consumer stops. Handlers run on several goroutines at once, so a
// Handler is safe for concurrent use.
type Handler func(ctx context.Context, record Record) error

// fieldsOf returns the fields of the entry that carries event, in order: at is event.At in UTC, in RFC 3339 with
// nanoseconds.
func fieldsOf(event outbox.Event) []string {
	return []string{
		fieldEventID, event.ID,
		fieldType, event.Type,
		fieldPayload, string(event.Payload),
		fieldAt, event.At.UTC().Format(time.RFC3339Nano),
		fieldTraceparent, event.Traceparent,
	}
}

// recordOf returns the record of message, delivered deliveries times. It returns an error wrapping errMalformed,
// which names the field, when message lacks an event ID, a type, a JSON payload or an RFC 3339 time.
func recordOf(message goredis.XMessage, deliveries int64) (Record, error) {
	event := outbox.Event{
		ID:          textOf(message, fieldEventID),
		Type:        textOf(message, fieldType),
		Payload:     json.RawMessage(textOf(message, fieldPayload)),
		Traceparent: textOf(message, fieldTraceparent),
	}
	at, err := time.Parse(time.RFC3339Nano, textOf(message, fieldAt))
	switch {
	case event.ID == "":
		return Record{}, fmt.Errorf("%w: no %s", errMalformed, fieldEventID)
	case event.Type == "":
		return Record{}, fmt.Errorf("%w: no %s", errMalformed, fieldType)
	case !json.Valid(event.Payload):
		return Record{}, fmt.Errorf("%w: %s is not JSON", errMalformed, fieldPayload)
	case err != nil:
		return Record{}, fmt.Errorf("%w: %s is not an RFC 3339 time", errMalformed, fieldAt)
	}
	event.At = at.UTC()

	return Record{
		EntryID:    message.ID,
		Event:      event,
		Deliveries: deliveries,
	}, nil
}

// textOf returns the field key of message, or "" when it has none.
func textOf(message goredis.XMessage, key string) string {
	value, _ := message.Values[key].(string)
	return value
}
