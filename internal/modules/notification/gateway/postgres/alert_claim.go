package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Claim returns at most limit alerts that are due at now, the longest due first, and makes them due again at retryAt.
// It passes over those another Claim is returning at the same moment.
func (r *AlertRepo) Claim(ctx context.Context, now, retryAt time.Time, limit int) ([]domain.Alert, error) {
	rows, err := r.db.Query(ctx,
		`WITH due AS (
		     SELECT product_id, account_id, send_at FROM stock_alerts
		      WHERE send_at <= $1 ORDER BY send_at LIMIT $3 FOR UPDATE SKIP LOCKED
		 ), claimed AS (
		     UPDATE stock_alerts AS alert SET send_at = $2 FROM due
		      WHERE alert.product_id = due.product_id AND alert.account_id = due.account_id
		     RETURNING alert.account_id, alert.product_id, alert.created_at, alert.available_at, due.send_at AS was_due_at
		 )
		 SELECT account_id, product_id, created_at, available_at FROM claimed ORDER BY was_due_at`,
		now, retryAt, limit)
	if err != nil {
		return nil, errstack.Wrap(err, "claim stock alerts")
	}
	alerts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Alert, error) {
		alert, err := pgx.RowToStructByPos[domain.Alert](row)
		alert.CreatedAt, alert.AvailableAt = alert.CreatedAt.UTC(), alert.AvailableAt.UTC()
		return alert, err
	})
	if err != nil {
		return nil, errstack.Wrap(err, "claim stock alerts")
	}
	return alerts, nil
}
