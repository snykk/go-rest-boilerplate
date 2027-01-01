package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

const (
	// alertBatch is the most alerts one SendStockAlerts sends.
	alertBatch = 100
	// alertRetry is how long an alert that was not sent waits for the next try.
	alertRetry = 5 * time.Minute
)

// SendStockAlerts emails the customers whose alerts are due, 100 of them at most, removes each alert once its email was
// sent, also when ctx has ended by then, and returns how many it sent. An alert whose email cannot be sent does not
// stop the others: it is tried again after 5 minutes, and removed unsent, logged at WARN, 24 hours after the product
// became available. An alert of an account that does not exist or of a product the store stopped selling is removed
// unsent too. When the process dies, or the store fails, between an email and the removal, the customer gets the email
// twice. The errors are returned joined.
func (u *NotificationUsecase) SendStockAlerts(ctx context.Context) (int, error) {
	now := u.deps.Clock.Now()
	alerts, err := u.deps.Alerts.Claim(ctx, now, now.Add(alertRetry), alertBatch)
	if err != nil || len(alerts) == 0 {
		return 0, err
	}
	productIDs := make([]string, len(alerts))
	for i, alert := range alerts {
		productIDs[i] = alert.ProductID
	}
	names, err := u.deps.Products.Names(ctx, productIDs)
	if err != nil {
		return 0, err
	}

	sent := 0
	var failures []error
	for _, alert := range alerts {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		emailed, err := u.sendStockAlert(ctx, alert, names[alert.ProductID], now)
		if emailed {
			sent++
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return sent, errors.Join(failures...)
}

// sendStockAlert emails the customer of alert that the product called name is available, unless there is no one to tell
// or nothing to tell any more, removes the alert, and reports whether it sent the email. name is empty for a product
// the store does not sell.
func (u *NotificationUsecase) sendStockAlert(
	ctx context.Context, alert domain.Alert, name string, now time.Time,
) (emailed bool, err error) {
	remove := func(ctx context.Context) error {
		return u.deps.Alerts.Delete(ctx, alert.AccountID, alert.ProductID)
	}
	if name == "" {
		return false, remove(ctx)
	}
	if alert.Outdated(now) {
		u.deps.Log.WarnContext(ctx, "stock alert dropped",
			slog.String("account_id", alert.AccountID), slog.String("product_id", alert.ProductID))
		return false, remove(ctx)
	}
	customer, err := u.deps.Customers.Customer(ctx, alert.AccountID)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		u.deps.Log.WarnContext(ctx, "account not found, email not sent", slog.String("account_id", alert.AccountID))
		return false, remove(ctx)
	}
	if err != nil {
		return false, err
	}

	if err := u.deps.Mail.BackInStock(ctx, customer, name); err != nil {
		return false, err
	}

	ctx, cancel := recording(ctx)
	defer cancel()
	return true, remove(ctx)
}
