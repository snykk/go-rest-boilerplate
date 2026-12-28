package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// Deps are what the notification use cases need.
type Deps struct {
	Customers Customers
	Products  Products
	Mail      Mail
	Inbox     Inbox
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
// send succeeded. When the process dies between the two, the event comes again and so does its email. An account that
// does not exist is logged at WARN and done with, since no email can reach it.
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
	return u.deps.Inbox.Record(ctx, eventID)
}
