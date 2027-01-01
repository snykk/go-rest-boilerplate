// Package cron runs the notification module's scheduled jobs over its use cases.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
)

//go:generate go tool mockgen -source=send_stock_alerts.go -destination=send_stock_alerts_mock_test.go -package=cron_test

// UseCases is what the jobs need from the notification use cases.
type UseCases interface {
	// SendStockAlerts emails the customers whose alerts are due and returns how many emails it sent.
	SendStockAlerts(ctx context.Context) (int, error)
}

// SendStockAlerts returns the job notification.stock-alerts: every minute it emails the customers who wait for a
// product that became available, and logs how many when there were any.
func SendStockAlerts(useCases UseCases, log *slog.Logger) cron.Job {
	return cron.Job{
		Name:    "notification.stock-alerts",
		Every:   time.Minute,
		Timeout: 50 * time.Second,
		Run: func(ctx context.Context) error {
			sent, err := useCases.SendStockAlerts(ctx)
			if sent > 0 {
				log.InfoContext(ctx, "stock alerts sent", slog.Int("count", sent))
			}
			return err
		},
	}
}
