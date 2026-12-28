package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// List returns the user's addresses, oldest first.
func (r *AddressRepo) List(ctx context.Context, userID string) ([]domain.Address, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+addressColumns+` FROM addresses WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, errstack.Wrap(err, "list addresses")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[addressRow])
	if err != nil {
		return nil, errstack.Wrap(err, "list addresses")
	}

	addresses := make([]domain.Address, len(found))
	for i, row := range found {
		addresses[i] = *row.toDomain()
	}
	return addresses, nil
}
