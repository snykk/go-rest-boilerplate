package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Unsettled returns the IDs of at most limit processing payments whose check time is not after now, the longest due
// first.
func (r *PaymentRepo) Unsettled(ctx context.Context, now time.Time, limit int) ([]string, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id FROM payments WHERE state = $1 AND check_at <= $2 ORDER BY check_at LIMIT $3`,
		domain.StateProcessing, now, limit)
	if err != nil {
		return nil, errstack.Wrap(err, "select unsettled payments")
	}
	paymentIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, errstack.Wrap(err, "select unsettled payments")
	}
	return paymentIDs, nil
}
