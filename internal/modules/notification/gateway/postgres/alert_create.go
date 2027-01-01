package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Create inserts alert, which is not due yet. It changes nothing when the account already has one for the product.
func (r *AlertRepo) Create(ctx context.Context, alert domain.Alert) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO stock_alerts (product_id, account_id, created_at) VALUES ($1, $2, $3)
		 ON CONFLICT (product_id, account_id) DO NOTHING`, alert.ProductID, alert.AccountID, alert.CreatedAt)
	return errstack.Wrap(err, "insert stock alert")
}
