package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// unnamed is what an email calls a product whose name the store no longer tells, since it stopped selling it.
const unnamed = "A product no longer sold"

// OrderPaid is the event that a customer paid an order. Amounts are in the minor unit of Currency.
type OrderPaid struct {
	// ID identifies the event: once its email was sent, it sends no other.
	ID        string
	OrderID   string
	AccountID string
	Lines     []OrderedLine
	Subtotal  int64
	Discount  int64
	Total     int64
	Currency  string
}

// OrderedLine is a product of an order, at the price it was ordered at.
type OrderedLine struct {
	ProductID string
	Quantity  int
	UnitPrice int64
}

// SendOrderConfirmation emails the customer what they bought and paid. It returns the error of a catalog, an account
// store, a mail server or an inbox that fails, so that the event is handled again.
func (u *NotificationUsecase) SendOrderConfirmation(ctx context.Context, event OrderPaid) error {
	return u.once(ctx, event.ID, event.AccountID, func(customer domain.Customer) error {
		lines, err := u.named(ctx, event.Lines)
		if err != nil {
			return err
		}
		return u.deps.Mail.OrderConfirmation(ctx, customer, domain.PaidOrder{
			ID:       event.OrderID,
			Lines:    lines,
			Subtotal: event.Subtotal,
			Discount: event.Discount,
			Total:    event.Total,
			Currency: event.Currency,
		})
	})
}

// named returns the ordered lines with the names of their products.
func (u *NotificationUsecase) named(ctx context.Context, ordered []OrderedLine) ([]domain.Line, error) {
	productIDs := make([]string, len(ordered))
	for i, line := range ordered {
		productIDs[i] = line.ProductID
	}
	names, err := u.deps.Products.Names(ctx, productIDs)
	if err != nil {
		return nil, err
	}

	lines := make([]domain.Line, len(ordered))
	for i, line := range ordered {
		name, sold := names[line.ProductID]
		if !sold {
			name = unnamed
		}
		lines[i] = domain.Line{Product: name, Quantity: line.Quantity, UnitPrice: line.UnitPrice}
	}
	return lines, nil
}
