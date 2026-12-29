package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Expired returns the orders of at most limit held uses whose expiry is not after now, oldest first.
func (r *HoldRepo) Expired(ctx context.Context, now time.Time, limit int) ([]string, error) {
	rows, err := r.db.Query(ctx,
		`SELECT order_id FROM voucher_holds WHERE state = $1 AND expires_at <= $2 ORDER BY expires_at LIMIT $3`,
		domain.StateHeld, now, limit)
	if err != nil {
		return nil, errstack.Wrap(err, "select expired holds")
	}
	orderIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, errstack.Wrap(err, "select expired holds")
	}
	return orderIDs, nil
}
