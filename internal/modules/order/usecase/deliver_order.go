package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// DeliverOrder records that a shipped order reached its customer, and announces it. It returns domain.ErrOrderNotFound,
// domain.ErrInvalidTransition for an order that is not on its way, and the store's error when it fails.
func (u *OrderUsecase) DeliverOrder(ctx context.Context, orderID string) (OrderView, error) {
	deliver := func(order *domain.Order, now time.Time) error { return order.Deliver(now) }
	return u.transition(ctx, orderID, deliver, func(events Events, order domain.OrderStored, now time.Time) error {
		return events.Delivered(ctx, contract.OrderDelivered{
			EventID:   u.deps.IDs.NewID(),
			OrderID:   order.ID,
			AccountID: order.AccountID,
			At:        now,
			Lines:     eventLinesOf(order.Lines),
		})
	})
}
