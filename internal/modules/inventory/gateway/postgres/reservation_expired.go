package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Expired returns the orders of at most limit held reservations whose expiry is not after now, oldest first.
func (r *ReservationRepo) Expired(ctx context.Context, now time.Time, limit int) ([]string, error) {
	rows, err := r.db.Query(ctx,
		`SELECT order_id FROM reservations WHERE state = $1 AND expires_at <= $2 ORDER BY expires_at LIMIT $3`,
		domain.StateHeld, now, limit)
	if err != nil {
		return nil, errstack.Wrap(err, "select expired reservations")
	}
	orderIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, errstack.Wrap(err, "select expired reservations")
	}
	return orderIDs, nil
}
