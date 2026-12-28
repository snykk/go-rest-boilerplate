package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// OrderCancelled is the event that an order was cancelled.
type OrderCancelled struct {
	// ID identifies the event: once its email was sent, it sends no other.
	ID        string
	OrderID   string
	AccountID string
	Reason    domain.Reason
}

// SendOrderCancellation emails the customer that their order was cancelled, and why. It returns the error of an account
// store, a mail server or an inbox that fails, so that the event is handled again.
func (u *NotificationUsecase) SendOrderCancellation(ctx context.Context, event OrderCancelled) error {
	return u.once(ctx, event.ID, event.AccountID, func(customer domain.Customer) error {
		return u.deps.Mail.OrderCancellation(ctx, customer, domain.CancelledOrder{
			ID:     event.OrderID,
			Reason: event.Reason,
		})
	})
}
