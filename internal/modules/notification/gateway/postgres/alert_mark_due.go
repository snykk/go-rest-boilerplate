package postgres

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// MarkDue makes the product's alerts due that are not yet and were created at availableAt or before.
func (r *AlertRepo) MarkDue(ctx context.Context, productID string, availableAt time.Time) error {
	_, err := r.db.Exec(ctx,
		`UPDATE stock_alerts SET available_at = $2, send_at = $2
		  WHERE product_id = $1 AND available_at IS NULL AND created_at <= $2`, productID, availableAt)
	return errstack.Wrap(err, "mark stock alerts due")
}
