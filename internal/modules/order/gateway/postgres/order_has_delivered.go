package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// HasDelivered reports whether a delivered order of the account has a line with the product.
func (r *OrderRepo) HasDelivered(ctx context.Context, accountID, productID string) (bool, error) {
	var delivered bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM orders JOIN order_lines ON order_lines.order_id = orders.id
		   WHERE orders.account_id = $1 AND orders.state = $2 AND order_lines.product_id = $3)`,
		accountID, domain.StateDelivered, productID).Scan(&delivered)
	if err != nil {
		return false, errstack.Wrap(err, "select delivered order")
	}
	return delivered, nil
}
