package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// GetOrder returns the order with the given ID. It returns domain.ErrOrderNotFound for an unknown ID and, to a
// customer, for the order of another account, and the store's error when it fails.
func (u *OrderUsecase) GetOrder(ctx context.Context, caller Caller, orderID string) (OrderView, error) {
	order, err := u.deps.Orders.ByID(ctx, orderID)
	if err != nil {
		return OrderView{}, err
	}
	if !caller.maySee(order) {
		return OrderView{}, domain.ErrOrderNotFound
	}
	return viewOf(order), nil
}
