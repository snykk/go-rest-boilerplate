package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Add adds the orders and the amounts of sales to the row of its day and currency, or makes it.
func (r *SalesRepo) Add(ctx context.Context, sales domain.DailySales) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO sales_daily AS stored (day, currency, orders, revenue, refunds) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (day, currency) DO UPDATE
		 SET orders = stored.orders + excluded.orders, revenue = stored.revenue + excluded.revenue,
		     refunds = stored.refunds + excluded.refunds`,
		sales.Day, sales.Currency, sales.Orders, sales.Revenue, sales.Refunds)
	return errstack.Wrap(err, "add daily sales")
}
