// Package cron runs the payment module's scheduled jobs over its use cases.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
)

//go:generate go tool mockgen -source=reconcile_payments.go -destination=reconcile_payments_mock_test.go -package=cron_test

// UseCases is what the jobs need from the payment use cases.
type UseCases interface {
	// ReconcilePayments asks the provider about the payments no webhook has settled, and returns how many it settled.
	ReconcilePayments(ctx context.Context) (usecase.Reconciled, error)
}

// ReconcilePayments returns the job payment.reconcile: every minute it settles the payments whose webhook did not come,
// and logs how many when there were any.
func ReconcilePayments(useCases UseCases, log *slog.Logger) cron.Job {
	return cron.Job{
		Name:    "payment.reconcile",
		Every:   time.Minute,
		Timeout: 50 * time.Second,
		Run: func(ctx context.Context) error {
			reconciled, err := useCases.ReconcilePayments(ctx)
			if reconciled.Succeeded > 0 || reconciled.Failed > 0 {
				log.InfoContext(ctx, "payments reconciled",
					slog.Int("succeeded", reconciled.Succeeded), slog.Int("failed", reconciled.Failed))
			}
			return err
		},
	}
}
