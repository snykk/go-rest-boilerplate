package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/propagation"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ErrInvalidEvent reports an event Append refuses: one with an empty ID or type, or a payload that is not valid
// JSON.
var ErrInvalidEvent = errors.New("invalid outbox event")

// Append writes event to the outbox table table in tx, waiting to be published, so it is kept only when tx
// commits. The row's traceparent is the W3C traceparent of ctx's span, or empty when ctx holds none; event's own
// Traceparent is ignored. table is a name from code, never user input; Append quotes it. Append refuses an event
// with an empty ID or type, or a payload that is not valid JSON, with an error wrapping ErrInvalidEvent, before it
// writes anything, so tx goes on. Any other failure, such as an ID that is not a UUID or one the table already
// holds, is returned wrapped with errstack, and leaves tx aborted as any failed statement does.
func Append(ctx context.Context, tx pgx.Tx, table string, event Event) error {
	if err := validate(event); err != nil {
		return errstack.Wrap(err, "append outbox event")
	}

	if _, err := tx.Exec(ctx, "INSERT INTO "+pgx.Identifier{table}.Sanitize()+
		" (id, type, payload, traceparent, created_at) VALUES ($1, $2, $3, $4, $5)",
		event.ID, event.Type, event.Payload, traceparent(ctx), event.At); err != nil {
		return errstack.Wrap(err, "append outbox event")
	}
	return nil
}

func validate(event Event) error {
	switch {
	case event.ID == "":
		return fmt.Errorf("%w: empty ID", ErrInvalidEvent)
	case event.Type == "":
		return fmt.Errorf("%w: empty type", ErrInvalidEvent)
	case !json.Valid(event.Payload):
		return fmt.Errorf("%w: payload is not valid JSON", ErrInvalidEvent)
	}
	return nil
}

// traceparent returns the W3C traceparent of ctx's span, or "" when ctx holds no valid span.
func traceparent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	return carrier.Get("traceparent")
}
