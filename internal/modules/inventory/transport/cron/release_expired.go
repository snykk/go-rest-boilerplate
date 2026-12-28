// Package cron runs the inventory module's scheduled jobs over its use cases.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
)

//go:generate go tool mockgen -source=release_expired.go -destination=release_expired_mock_test.go -package=cron_test

// UseCases is what the jobs need from the reservation use cases.
type UseCases interface {
	// ReleaseExpired releases the expired reservations of orders never placed and returns how many it released.
	ReleaseExpired(ctx context.Context) (int, error)
}

// ReleaseExpired returns the job inventory.release-expired: every minute it gives back the stock of checkouts that
// died before their order was placed, and logs how many reservations it released when there were any.
func ReleaseExpired(useCases UseCases, log *slog.Logger) cron.Job {
	return cron.Job{
		Name:    "inventory.release-expired",
		Every:   time.Minute,
		Timeout: 30 * time.Second,
		Run: func(ctx context.Context) error {
			released, err := useCases.ReleaseExpired(ctx)
			if released > 0 {
				log.InfoContext(ctx, "expired reservations released", slog.Int("count", released))
			}
			return err
		},
	}
}
