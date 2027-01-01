package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// OutboxTable is the table the module's events wait in until the relay has published them.
const OutboxTable = "payment_outbox"

// Events writes the module's events to its outbox in the transaction it runs on, so an event is published only if the
// change it announces commits.
type Events struct {
	transaction pgx.Tx
}

var _ usecase.Events = (*Events)(nil)

// NewEvents returns Events that write in transaction.
func NewEvents(transaction pgx.Tx) *Events {
	return &Events{transaction: transaction}
}

// Succeeded announces a payment that was paid.
func (e *Events) Succeeded(ctx context.Context, event contract.PaymentSucceeded) error {
	return e.append(ctx, event.EventID, contract.TypePaymentSucceeded, event.At, event)
}

// Failed announces a payment that failed.
func (e *Events) Failed(ctx context.Context, event contract.PaymentFailed) error {
	return e.append(ctx, event.EventID, contract.TypePaymentFailed, event.At, event)
}

// RefundSucceeded announces a payment whose money went back.
func (e *Events) RefundSucceeded(ctx context.Context, event contract.RefundSucceeded) error {
	return e.append(ctx, event.EventID, contract.TypeRefundSucceeded, event.At, event)
}

// RefundFailed announces a refund that was given up.
func (e *Events) RefundFailed(ctx context.Context, event contract.RefundFailed) error {
	return e.append(ctx, event.EventID, contract.TypeRefundFailed, event.At, event)
}

func (e *Events) append(ctx context.Context, eventID, eventType string, at time.Time, event any) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return errstack.Wrap(err, "encode event")
	}
	return outbox.Append(ctx, e.transaction, OutboxTable, outbox.Event{
		ID:      eventID,
		Type:    eventType,
		Payload: payload,
		At:      at,
	})
}
