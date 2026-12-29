package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// WebhookEvents remembers the provider's events the module has handled in the payment_webhook_events table.
type WebhookEvents struct {
	db database.Querier
}

var _ usecase.WebhookEvents = (*WebhookEvents)(nil)

// NewWebhookEvents returns WebhookEvents that record on querier.
func NewWebhookEvents(querier database.Querier) *WebhookEvents {
	return &WebhookEvents{db: querier}
}

// Seen records the event and reports whether it was recorded before. While another transaction holds an uncommitted
// record of the event, it waits for that one to end.
func (e *WebhookEvents) Seen(ctx context.Context, eventID string) (bool, error) {
	tag, err := e.db.Exec(ctx,
		`INSERT INTO payment_webhook_events (event_id, seen_at) VALUES ($1, now()) ON CONFLICT DO NOTHING`, eventID)
	if err != nil {
		return false, errstack.Wrap(err, "record webhook event")
	}
	return tag.RowsAffected() == 0, nil
}
