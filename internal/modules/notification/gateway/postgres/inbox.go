// Package postgres keeps in PostgreSQL which events the notification module has sent emails for, and the alerts of
// customers who wait for a product.
package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/inbox"
)

const (
	inboxTable = "notification_inbox"
	consumer   = "notification"
)

// Inbox remembers events in the notification_inbox table. It is safe for concurrent use when it runs on a pool.
type Inbox struct {
	db database.Querier
}

var _ usecase.Inbox = (*Inbox)(nil)

// NewInbox returns an Inbox that queries through querier.
func NewInbox(querier database.Querier) *Inbox {
	return &Inbox{db: querier}
}

// Handled reports whether the event, whose ID is a UUID, was recorded.
func (i *Inbox) Handled(ctx context.Context, eventID string) (bool, error) {
	var handled bool
	err := i.db.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM "+inboxTable+" WHERE consumer = $1 AND event_id = $2)",
		consumer, eventID).Scan(&handled)
	return handled, errstack.Wrap(err, "select notification event")
}

// Record records the event, whose ID is a UUID, in a transaction of its own (see inbox.Seen).
func (i *Inbox) Record(ctx context.Context, eventID string) error {
	return database.InTransaction(ctx, i.db, "record notification event", func(transaction pgx.Tx) error {
		_, err := inbox.Seen(ctx, transaction, inboxTable, consumer, eventID)
		return err
	})
}
