package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Delete removes the account's alert for the product, if it has one.
func (r *AlertRepo) Delete(ctx context.Context, accountID, productID string) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM stock_alerts WHERE product_id = $1 AND account_id = $2`, productID, accountID)
	return errstack.Wrap(err, "delete stock alert")
}
