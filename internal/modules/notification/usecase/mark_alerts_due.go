package usecase

import (
	"context"
	"time"
)

// StockAvailable is the event that a product became available at At.
type StockAvailable struct {
	ProductID string
	At        time.Time
}

// MarkAlertsDue makes the alerts that waited for the product due, for SendStockAlerts to send. One set after the
// product became available waits for the next time, and one already due stays as it is, so handling the event again
// changes nothing. It returns the store's error when it fails.
func (u *NotificationUsecase) MarkAlertsDue(ctx context.Context, event StockAvailable) error {
	return u.deps.Alerts.MarkDue(ctx, event.ProductID, event.At)
}
