package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// OutboxTable is the table the module's events wait in until the relay has published them.
const OutboxTable = "order_outbox"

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

// Placed announces a new order.
func (e *Events) Placed(ctx context.Context, event contract.OrderPlaced) error {
	return e.append(ctx, event.EventID, contract.TypeOrderPlaced, event.At, event)
}

// Paid announces an order that was paid.
func (e *Events) Paid(ctx context.Context, event contract.OrderPaid) error {
	return e.append(ctx, event.EventID, contract.TypeOrderPaid, event.At, event)
}

// Cancelled announces a cancelled order.
func (e *Events) Cancelled(ctx context.Context, event contract.OrderCancelled) error {
	return e.append(ctx, event.EventID, contract.TypeOrderCancelled, event.At, event)
}

// RefundRequested asks for the money of an order's payment to go back.
func (e *Events) RefundRequested(ctx context.Context, event contract.OrderRefundRequested) error {
	return e.append(ctx, event.EventID, contract.TypeOrderRefundRequested, event.At, event)
}

// Refunded announces a cancelled order whose money went back.
func (e *Events) Refunded(ctx context.Context, event contract.OrderRefunded) error {
	return e.append(ctx, event.EventID, contract.TypeOrderRefunded, event.At, event)
}

// Shipped announces a shipped order.
func (e *Events) Shipped(ctx context.Context, event contract.OrderShipped) error {
	return e.append(ctx, event.EventID, contract.TypeOrderShipped, event.At, event)
}

// Delivered announces a delivered order.
func (e *Events) Delivered(ctx context.Context, event contract.OrderDelivered) error {
	return e.append(ctx, event.EventID, contract.TypeOrderDelivered, event.At, event)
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
