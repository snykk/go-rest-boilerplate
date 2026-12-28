package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// CancelOrder cancels a pending order for the caller and announces it, so its stock and its voucher are given back. It
// returns domain.ErrOrderNotFound as GetOrder does, domain.ErrInvalidTransition for an order that is no longer pending,
// and the store's error when it fails.
func (u *OrderUsecase) CancelOrder(ctx context.Context, caller Caller, orderID string) (OrderView, error) {
	reason := contract.ReasonCustomer
	if caller.Staff {
		reason = contract.ReasonStaff
	}
	order, _, err := u.cancel(ctx, orderID, reason, func(order *domain.Order, now time.Time) (bool, error) {
		if !caller.maySee(order) {
			return false, domain.ErrOrderNotFound
		}
		return true, order.Cancel(reason, now)
	})
	if err != nil {
		return OrderView{}, err
	}
	return viewOf(order), nil
}
