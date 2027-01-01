// Package cron runs the cart module's scheduled jobs over its use cases.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
)

//go:generate go tool mockgen -source=remove_stale_carts.go -destination=remove_stale_carts_mock_test.go -package=cron_test

// UseCases is what the jobs need from the cart use cases.
type UseCases interface {
	// RemoveStaleCarts removes the carts nobody changed for long, and returns how many.
	RemoveStaleCarts(ctx context.Context) (int, error)
}

// RemoveStaleCarts returns the job cart.cleanup: every hour it removes the carts nobody changed for long, and logs how
// many when there were any.
func RemoveStaleCarts(useCases UseCases, log *slog.Logger) cron.Job {
	return cron.Job{
		Name:    "cart.cleanup",
		Every:   time.Hour,
		Timeout: 30 * time.Second,
		Run: func(ctx context.Context) error {
			removed, err := useCases.RemoveStaleCarts(ctx)
			if removed > 0 {
				log.InfoContext(ctx, "stale carts removed", slog.Int("count", removed))
			}
			return err
		},
	}
}
