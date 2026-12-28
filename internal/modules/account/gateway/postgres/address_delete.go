package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// Delete removes the user's address with the given ID. It returns domain.ErrAddressNotFound when the user has none
// with that ID, including when either ID is not a UUID.
func (r *AddressRepo) Delete(ctx context.Context, userID, addressID string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM addresses WHERE id = $1 AND user_id = $2`, addressID, userID)
	if err != nil {
		return translateAddress(err, "delete address")
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrAddressNotFound
	}
	return nil
}
