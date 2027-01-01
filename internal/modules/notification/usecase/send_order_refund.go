package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// OrderRefunded is the event that the money of a paid order went back after it was cancelled. Amount is in the minor
// unit of Currency.
type OrderRefunded struct {
	// ID identifies the event: once its email was sent, it sends no other.
	ID        string
	OrderID   string
	AccountID string
	Amount    int64
	Currency  string
}

// SendOrderRefund emails the customer that their order was cancelled and what went back to them. It returns the error
// of an account store, a mail server or an inbox that fails, so that the event is handled again.
func (u *NotificationUsecase) SendOrderRefund(ctx context.Context, event OrderRefunded) error {
	return u.once(ctx, event.ID, event.AccountID, func(customer domain.Customer) error {
		return u.deps.Mail.OrderRefund(ctx, customer, domain.RefundedOrder{
			ID:       event.OrderID,
			Amount:   event.Amount,
			Currency: event.Currency,
		})
	})
}
