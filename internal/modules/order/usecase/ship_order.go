package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// ShipOrder records that a paid order left the store, to be followed by tracking, and announces it. It returns
// domain.ErrOrderNotFound, domain.ErrInvalidTracking, domain.ErrInvalidTransition for an order that is not paid or was
// shipped before, and the store's error when it fails.
func (u *OrderUsecase) ShipOrder(ctx context.Context, orderID, tracking string) (OrderView, error) {
	ship := func(order *domain.Order, now time.Time) error { return order.Ship(tracking, now) }
	return u.transition(ctx, orderID, ship, func(events Events, order domain.OrderStored, now time.Time) error {
		return events.Shipped(ctx, contract.OrderShipped{
			EventID:   u.deps.IDs.NewID(),
			OrderID:   order.ID,
			AccountID: order.AccountID,
			At:        now,
			Tracking:  order.Tracking,
		})
	})
}
