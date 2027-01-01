package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// RecordRefund records in a cancelled order's history that the money of its payment went back, once however often the
// event comes. An order in any other state does not change. It returns domain.ErrOrderNotFound for an unknown order, and
// the store's error when it fails.
func (u *OrderUsecase) RecordRefund(ctx context.Context, event PaymentEvent) error {
	now := u.deps.Clock.Now()
	return u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, event.ID)
		if err != nil || seen {
			return err
		}
		_, err = repositories.Orders.Update(ctx, event.OrderID, func(order *domain.Order) error {
			order.RecordRefund(now)
			return nil
		})
		return err
	})
}
