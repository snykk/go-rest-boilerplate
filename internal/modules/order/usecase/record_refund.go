package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// RecordRefund records that the money of the order's payment went back, once however often the event comes. An order
// that awaits its refund becomes refunded and is announced with it, both or neither. A cancelled one, paid too late,
// only notes it in its history, and an order in any other state does not change. It returns domain.ErrOrderNotFound for
// an unknown order, and the store's error when it fails.
func (u *OrderUsecase) RecordRefund(ctx context.Context, event PaymentEvent) error {
	now := u.deps.Clock.Now()
	return u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, event.ID)
		if err != nil || seen {
			return err
		}
		refunded := false
		changed, err := repositories.Orders.Update(ctx, event.OrderID, func(order *domain.Order) error {
			refunded = order.RecordRefund(now)
			return nil
		})
		if err != nil || !refunded {
			return err
		}
		order := changed.Stored()
		return repositories.Events.Refunded(ctx, contract.OrderRefunded{
			EventID:   u.deps.IDs.NewID(),
			OrderID:   order.ID,
			AccountID: order.AccountID,
			PaymentID: event.PaymentID,
			At:        now,
			Amount:    event.Amount,
			Currency:  order.Currency,
		})
	})
}
