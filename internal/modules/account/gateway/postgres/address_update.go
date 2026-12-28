package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Update applies change to the user's address with the given ID and saves it while it holds the address's row lock,
// so concurrent updates of one address apply one after the other. It runs in a transaction of its own, or in a
// savepoint when the repository runs on a transaction. It returns domain.ErrAddressNotFound when the user has no
// address with that ID, including when either ID is not a UUID, and change's error with nothing saved.
func (r *AddressRepo) Update(
	ctx context.Context, userID, addressID string, change func(address *domain.Address) error,
) (*domain.Address, error) {
	var address *domain.Address
	err := database.InTransaction(ctx, r.db, "change address", func(transaction pgx.Tx) error {
		var err error
		address, err = queryAddress(ctx, transaction, "lock address",
			`SELECT `+addressColumns+` FROM addresses WHERE id = $1 AND user_id = $2 FOR UPDATE`, addressID, userID)
		if err != nil {
			return err
		}

		if err := change(address); err != nil {
			return err
		}

		saved := address.Stored()
		_, err = transaction.Exec(ctx,
			`UPDATE addresses
			    SET recipient = $2, phone = $3, street = $4, city = $5, postal_code = $6, note = $7, updated_at = $8
			  WHERE id = $1`,
			saved.ID, saved.Details.Recipient, saved.Details.Phone, saved.Details.Street, saved.Details.City,
			saved.Details.PostalCode, saved.Details.Note, saved.UpdatedAt)
		if err != nil {
			return errstack.Wrap(err, "update address")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return address, nil
}
