package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// OrderDelivered is the event that an order reached its customer.
type OrderDelivered struct {
	// ID identifies the event: once its email was sent, it sends no other.
	ID         string
	OrderID    string
	AccountID  string
	ProductIDs []string
}

// SendOrderDelivery emails the customer that their order was delivered, and what was in it. It returns the error of a
// catalog, an account store, a mail server or an inbox that fails, so that the event is handled again.
func (u *NotificationUsecase) SendOrderDelivery(ctx context.Context, event OrderDelivered) error {
	return u.once(ctx, event.ID, event.AccountID, func(customer domain.Customer) error {
		products, err := u.names(ctx, event.ProductIDs)
		if err != nil {
			return err
		}
		return u.deps.Mail.OrderDelivery(ctx, customer, domain.DeliveredOrder{ID: event.OrderID, Products: products})
	})
}
