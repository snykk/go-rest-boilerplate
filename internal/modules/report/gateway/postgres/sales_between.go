package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Between returns the stored days of the period, by day and then by currency.
func (r *SalesRepo) Between(ctx context.Context, period domain.Period) ([]domain.DailySales, error) {
	rows, err := r.db.Query(ctx,
		`SELECT day, currency, orders, revenue, refunds FROM sales_daily
		  WHERE day BETWEEN $1 AND $2 ORDER BY day, currency`, period.From, period.To)
	if err != nil {
		return nil, errstack.Wrap(err, "select daily sales")
	}
	days, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.DailySales])
	if err != nil {
		return nil, errstack.Wrap(err, "select daily sales")
	}
	return days, nil
}
