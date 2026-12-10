// Package inbox records the events a consumer has handled, so an event delivered again, by a redelivery or a
// relay that published it twice, has the effect of one. A handler calls Seen in the transaction of its change and
// skips the change when the event was seen.
//
// Every module that consumes events creates its inbox table, named <module>_inbox, in a migration of its own with
// this layout, shown for a module named inventory:
//
//	CREATE TABLE inventory_inbox (
//	    consumer text,
//	    event_id uuid,
//	    seen_at  timestamptz NOT NULL,
//	    PRIMARY KEY (consumer, event_id)
//	);
package inbox

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Seen records in tx that consumer has handled the event eventID, in the inbox table table, and reports whether it had
// been recorded before: false the first time, true after. The record commits or rolls back with tx, so the event of a
// handler that fails is not recorded. While another transaction holds an uncommitted record of the same consumer and
// event, Seen waits for it to end: it then reports true when that transaction committed, and false when it rolled back;
// that needs tx at Postgres's default isolation, READ COMMITTED. Records of other consumers of the same event do not
// count. table is a name from code, never user input; Seen quotes it. A failure, such as an event ID that is not a
// UUID, is returned wrapped with errstack, and leaves tx aborted as any failed statement does.
func Seen(ctx context.Context, tx pgx.Tx, table, consumer, eventID string) (bool, error) {
	tag, err := tx.Exec(ctx, "INSERT INTO "+pgx.Identifier{table}.Sanitize()+
		" (consumer, event_id, seen_at) VALUES ($1, $2, now()) ON CONFLICT (consumer, event_id) DO NOTHING",
		consumer, eventID)
	if err != nil {
		return false, errstack.Wrap(err, "record inbox event")
	}
	return tag.RowsAffected() == 0, nil
}
