package database

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// InTransaction runs fn in a transaction on db: on a pool, a transaction of its own; on a transaction, a
// savepoint. It commits when fn returns nil. When fn fails it rolls back and returns fn's error unchanged, and
// when fn panics it rolls back and the panic goes on. A failure to begin or to commit is returned wrapped with
// errstack, its message naming operation, so a log shows where it happened.
func InTransaction(ctx context.Context, db Querier, operation string, fn func(transaction pgx.Tx) error) error {
	transaction, err := db.Begin(ctx)
	if err != nil {
		return errstack.Wrap(err, operation+": begin transaction")
	}
	defer func() { _ = transaction.Rollback(ctx) }()

	if err := fn(transaction); err != nil {
		return err
	}

	if err := transaction.Commit(ctx); err != nil {
		return errstack.Wrap(err, operation+": commit transaction")
	}
	return nil
}
