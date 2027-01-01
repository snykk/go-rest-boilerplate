package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// OutboxTable is the table the module's events wait in until the relay has published them.
const OutboxTable = "inventory_outbox"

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

// StockAvailable announces a product that became available.
func (e *Events) StockAvailable(ctx context.Context, event contract.StockAvailable) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return errstack.Wrap(err, "encode event")
	}
	return outbox.Append(ctx, e.transaction, OutboxTable, outbox.Event{
		ID:      event.EventID,
		Type:    contract.TypeStockAvailable,
		Payload: payload,
		At:      event.At,
	})
}
