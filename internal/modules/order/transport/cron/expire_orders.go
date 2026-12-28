// Package cron runs the order module's scheduled jobs over its use cases.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
)

//go:generate go tool mockgen -source=expire_orders.go -destination=expire_orders_mock_test.go -package=cron_test

// UseCases is what the jobs need from the order use cases.
type UseCases interface {
	// ExpireOrders cancels the pending orders whose payment window has passed and returns how many it cancelled.
	ExpireOrders(ctx context.Context) (int, error)
}

// ExpireOrders returns the job order.expire: every minute it cancels the orders nobody paid in time, and logs how many
// when there were any.
func ExpireOrders(useCases UseCases, log *slog.Logger) cron.Job {
	return cron.Job{
		Name:    "order.expire",
		Every:   time.Minute,
		Timeout: 30 * time.Second,
		Run: func(ctx context.Context) error {
			expired, err := useCases.ExpireOrders(ctx)
			if expired > 0 {
				log.InfoContext(ctx, "expired orders cancelled", slog.Int("count", expired))
			}
			return err
		},
	}
}
