package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// unnamed is what an email calls a product whose name the store no longer tells, since it stopped selling it.
const unnamed = "A product no longer sold"

// recordTimeout bounds recording that an email was sent.
const recordTimeout = 5 * time.Second

// Deps are what the notification use cases need.
type Deps struct {
	Customers Customers
	Products  Products
	Mail      Mail
	Inbox     Inbox
	Alerts    AlertRepository
	Clock     Clock
	Log       *slog.Logger
}

// NotificationUsecase holds the notification use cases, one method per file. It is safe for concurrent use when its
// deps are.
type NotificationUsecase struct {
	deps Deps
}

// NewNotificationUsecase returns a NotificationUsecase over deps.
func NewNotificationUsecase(deps Deps) *NotificationUsecase {
	return &NotificationUsecase{deps: deps}
}

// once calls send for the customer of the account, unless it was done for the event before, and records the event after
// send succeeded, also when ctx has ended by then. When the process dies or the inbox fails between the two, the event
// comes again and so does its email. An account that does not exist is logged at WARN and done with, since no email can
// reach it.
func (u *NotificationUsecase) once(
	ctx context.Context, eventID, accountID string, send func(customer domain.Customer) error,
) error {
	handled, err := u.deps.Inbox.Handled(ctx, eventID)
	if err != nil || handled {
		return err
	}
	customer, err := u.deps.Customers.Customer(ctx, accountID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		u.deps.Log.WarnContext(ctx, "account not found, email not sent", slog.String("account_id", accountID))
		return nil
	}
	if err != nil {
		return err
	}

	if err := send(customer); err != nil {
		return err
	}

	ctx, cancel := recording(ctx)
	defer cancel()
	return u.deps.Inbox.Record(ctx, eventID)
}

// recording returns a context for recording that an email was sent: it keeps ctx's values but not its end, and ends
// after recordTimeout.
func recording(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
}

// names returns what an email calls each of the products, in their order.
func (u *NotificationUsecase) names(ctx context.Context, productIDs []string) ([]string, error) {
	sold, err := u.deps.Products.Names(ctx, productIDs)
	if err != nil {
		return nil, err
	}

	names := make([]string, len(productIDs))
	for i, productID := range productIDs {
		name, ok := sold[productID]
		if !ok {
			name = unnamed
		}
		names[i] = name
	}
	return names, nil
}
