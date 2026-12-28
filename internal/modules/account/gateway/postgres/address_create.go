package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Create inserts address. It counts the user's addresses while it holds the user's row lock, so creations at the
// same time apply one after the other, and returns domain.ErrAddressLimit when the user already holds
// domain.MaxAddresses. It runs in a transaction of its own, or in a savepoint when the repository runs on a
// transaction.
func (r *AddressRepo) Create(ctx context.Context, address *domain.Address) error {
	stored := address.Stored()
	return database.InTransaction(ctx, r.db, "create address", func(transaction pgx.Tx) error {
		if err := lockUser(ctx, transaction, stored.UserID); err != nil {
			return err
		}

		var held int
		err := transaction.QueryRow(ctx,
			`SELECT count(*) FROM addresses WHERE user_id = $1`, stored.UserID).Scan(&held)
		if err != nil {
			return errstack.Wrap(err, "count addresses")
		}
		if held >= domain.MaxAddresses {
			return domain.ErrAddressLimit
		}

		details := stored.Details
		_, err = transaction.Exec(ctx,
			`INSERT INTO addresses (`+addressColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			stored.ID, stored.UserID, details.Recipient, details.Phone, details.Street, details.City,
			details.PostalCode, details.Note, stored.CreatedAt, stored.UpdatedAt)
		if err != nil {
			return errstack.Wrap(err, "insert address")
		}
		return nil
	})
}
