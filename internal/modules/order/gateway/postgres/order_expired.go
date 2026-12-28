package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Expired returns the IDs of at most limit pending orders whose expiry is not after now, oldest first.
func (r *OrderRepo) Expired(ctx context.Context, now time.Time, limit int) ([]string, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id FROM orders WHERE state = $1 AND expires_at <= $2 ORDER BY expires_at LIMIT $3`,
		domain.StatePending, now, limit)
	if err != nil {
		return nil, errstack.Wrap(err, "select expired orders")
	}
	orderIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, errstack.Wrap(err, "select expired orders")
	}
	return orderIDs, nil
}
