package postgres

import (
	"context"
	"fmt"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// List returns the page of the account's orders, or of every account's when accountID is empty, from offset, newest
// first and limit at most, and the number of all.
func (r *OrderRepo) List(ctx context.Context, accountID string, limit, offset int) ([]domain.Order, int, error) {
	where, args := "", []any{}
	if accountID != "" {
		where, args = ` WHERE account_id = $1`, append(args, accountID)
	}
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM orders`+where, args...).Scan(&total); err != nil {
		return nil, 0, errstack.Wrap(err, "count orders")
	}

	page := fmt.Sprintf(` ORDER BY placed_at DESC, id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	orders, err := queryOrders(ctx, r.db, "list orders", `SELECT `+orderColumns+` FROM orders`+where+page,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}
