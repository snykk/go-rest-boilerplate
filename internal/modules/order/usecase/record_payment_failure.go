package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// RecordPaymentFailure records in the order's history that a payment of it failed for reason, once however often the
// event comes. The order keeps its state, so a pending one can be paid again while its time lasts. It returns
// domain.ErrOrderNotFound for an unknown order, and the store's error when it fails.
func (u *OrderUsecase) RecordPaymentFailure(ctx context.Context, event PaymentEvent, reason string) error {
	now := u.deps.Clock.Now()
	return u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, event.ID)
		if err != nil || seen {
			return err
		}
		_, err = repositories.Orders.Update(ctx, event.OrderID, func(order *domain.Order) error {
			order.RecordPaymentFailure(reason, now)
			return nil
		})
		return err
	})
}
