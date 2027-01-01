package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// OrderShipped is the event that an order left the store.
type OrderShipped struct {
	// ID identifies the event: once its email was sent, it sends no other.
	ID        string
	OrderID   string
	AccountID string
	Tracking  string
}

// SendOrderShipment emails the customer that their order is on its way, and how to follow it. It returns the error of
// an account store, a mail server or an inbox that fails, so that the event is handled again.
func (u *NotificationUsecase) SendOrderShipment(ctx context.Context, event OrderShipped) error {
	return u.once(ctx, event.ID, event.AccountID, func(customer domain.Customer) error {
		return u.deps.Mail.OrderShipment(ctx, customer, domain.ShippedOrder{
			ID:       event.OrderID,
			Tracking: event.Tracking,
		})
	})
}
