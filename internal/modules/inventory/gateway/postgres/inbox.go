package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/inbox"
)

// Inbox remembers the events the module has handled in the inventory_inbox table, in the transaction it runs on.
type Inbox struct {
	transaction pgx.Tx
}

var _ usecase.Inbox = (*Inbox)(nil)

// NewInbox returns an Inbox that records in transaction.
func NewInbox(transaction pgx.Tx) *Inbox {
	return &Inbox{transaction: transaction}
}

// Seen records the event, whose ID is a UUID, and reports whether it was recorded before (see inbox.Seen).
func (i *Inbox) Seen(ctx context.Context, eventID string) (bool, error) {
	return inbox.Seen(ctx, i.transaction, "inventory_inbox", "inventory", eventID)
}
