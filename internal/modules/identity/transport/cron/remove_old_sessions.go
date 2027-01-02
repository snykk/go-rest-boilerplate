// Package cron runs the identity module's scheduled jobs over its use cases.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
)

//go:generate go tool mockgen -source=remove_old_sessions.go -destination=remove_old_sessions_mock_test.go -package=cron_test

// UseCases is what the jobs need from the identity use cases.
type UseCases interface {
	// RemoveOldSessions removes the sessions that expired long ago, and returns how many, also when it fails halfway.
	RemoveOldSessions(ctx context.Context) (int, error)
}

// RemoveOldSessions returns the job identity.session-cleanup: every hour it removes the sessions that expired long ago,
// and logs how many when there were any.
func RemoveOldSessions(useCases UseCases, log *slog.Logger) cron.Job {
	return cron.Job{
		Name:    "identity.session-cleanup",
		Every:   time.Hour,
		Timeout: time.Minute,
		Run: func(ctx context.Context) error {
			removed, err := useCases.RemoveOldSessions(ctx)
			if removed > 0 {
				log.InfoContext(ctx, "old sessions removed", slog.Int("count", removed))
			}
			return err
		},
	}
}
