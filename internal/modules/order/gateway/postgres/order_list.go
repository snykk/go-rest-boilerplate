package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// List returns the page of orders the query asks for, newest first, and the number of all it is a page of.
func (r *OrderRepo) List(ctx context.Context, query usecase.OrderQuery) ([]domain.Order, int, error) {
	where, args := filterOf(query)
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM orders`+where, args...).Scan(&total); err != nil {
		return nil, 0, errstack.Wrap(err, "count orders")
	}

	page := fmt.Sprintf(` ORDER BY placed_at DESC, id DESC LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	orders, err := queryOrders(ctx, r.db, "list orders", `SELECT `+orderColumns+` FROM orders`+where+page,
		append(args, query.Limit, query.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	return orders, total, nil
}

// filterOf returns the WHERE clause that selects the orders of the query, empty when it selects all, and its arguments.
func filterOf(query usecase.OrderQuery) (where string, args []any) {
	var conditions []string
	if query.AccountID != "" {
		args = append(args, query.AccountID)
		conditions = append(conditions, fmt.Sprintf(`account_id = $%d`, len(args)))
	}
	if query.State != "" {
		args = append(args, query.State)
		conditions = append(conditions, fmt.Sprintf(`state = $%d`, len(args)))
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return ` WHERE ` + strings.Join(conditions, ` AND `), args
}
