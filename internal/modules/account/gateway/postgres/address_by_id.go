package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// ByID returns the user's address with the given ID. It returns domain.ErrAddressNotFound when the user has none
// with that ID, including when either ID is not a UUID.
func (r *AddressRepo) ByID(ctx context.Context, userID, addressID string) (*domain.Address, error) {
	return queryAddress(ctx, r.db, "select address",
		`SELECT `+addressColumns+` FROM addresses WHERE id = $1 AND user_id = $2`, addressID, userID)
}
