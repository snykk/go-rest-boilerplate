package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// ByID returns the order with the given ID, or domain.ErrOrderNotFound.
func (r *OrderRepo) ByID(ctx context.Context, id string) (*domain.Order, error) {
	return queryOrder(ctx, r.db, "select order", `SELECT `+orderColumns+` FROM orders WHERE id = $1`, id)
}
