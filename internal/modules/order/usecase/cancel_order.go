package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// CancelOrder cancels an order that has not left the store for the caller. A pending one is cancelled and announced, so
// its stock and its voucher are given back. A paid one awaits its refund, which is requested with it, both or neither.
// It returns domain.ErrOrderNotFound as GetOrder does, domain.ErrInvalidTransition for an order in any other state, and
// the store's error when it fails.
func (u *OrderUsecase) CancelOrder(ctx context.Context, caller Caller, orderID string) (OrderView, error) {
	reason, refundReason := contract.ReasonCustomer, contract.RefundReasonCustomer
	if caller.Staff {
		reason, refundReason = contract.ReasonStaff, contract.RefundReasonStaff
	}
	cancel := func(order *domain.Order, now time.Time) error {
		if !caller.maySee(order) {
			return domain.ErrOrderNotFound
		}
		return order.Cancel(reason, now)
	}
	return u.transition(ctx, orderID, cancel, func(events Events, order domain.OrderStored, now time.Time) error {
		if order.State == domain.StateCancelled {
			return events.Cancelled(ctx, u.cancelled(order, reason, now))
		}
		return events.RefundRequested(ctx, contract.OrderRefundRequested{
			EventID:   u.deps.IDs.NewID(),
			OrderID:   order.ID,
			PaymentID: order.PaymentID,
			At:        now,
			Amount:    order.Total,
			Currency:  order.Currency,
			Reason:    refundReason,
		})
	})
}

func (u *OrderUsecase) cancelled(order domain.OrderStored, reason string, now time.Time) contract.OrderCancelled {
	return contract.OrderCancelled{
		EventID:   u.deps.IDs.NewID(),
		OrderID:   order.ID,
		AccountID: order.AccountID,
		At:        now,
		Reason:    reason,
	}
}
