//go:build integration

package postgres_test

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// paidProvider says of every intent that it was paid.
type paidProvider struct {
	usecase.Provider
}

func (paidProvider) Intent(context.Context, string) (usecase.IntentOutcome, error) {
	return usecase.IntentOutcome{Settled: true, Paid: true}, nil
}

// A payment that a webhook and the reconciliation settle at the same moment is settled by one of them and announced
// once.
func TestSettleConcurrently(t *testing.T) {
	const payments = 20
	pool := newPool(t)
	repo := postgres.NewPaymentRepo(pool)
	useCase := usecase.NewPaymentUsecase(usecase.PaymentDeps{
		Payments:       repo,
		Unit:           postgres.NewUnitOfWork(pool),
		Provider:       paidProvider{},
		Clock:          clock.Real{},
		IDs:            id.Generator{},
		Log:            slog.New(slog.DiscardHandler),
		ReconcileAfter: reconcileAfter,
	})

	for n := range payments {
		intentID := fmt.Sprintf("pi_%d", n)
		paymentID := addProcessing(t, repo, newPayment(id.New(), id.New(), baseTime), intentID)
		var byWebhook bool
		var reconciled usecase.Reconciled
		var webhookErr, reconcileErr error
		var settling sync.WaitGroup
		settling.Go(func() {
			settlement := usecase.Settlement{EventID: "evt_" + intentID, IntentID: intentID, Paid: true}
			byWebhook, webhookErr = useCase.SettlePayment(t.Context(), settlement)
		})
		settling.Go(func() { reconciled, reconcileErr = useCase.ReconcilePayments(t.Context()) })
		settling.Wait()

		if webhookErr != nil || reconcileErr != nil {
			t.Fatalf("settle = %v and %v, want nil", webhookErr, reconcileErr)
		}
		if byWebhook == (reconciled.Succeeded == 1) {
			t.Errorf("settled by the webhook: %t, reconciled: %+v, want one of them", byWebhook, reconciled)
		}
		var events int
		err := pool.QueryRow(t.Context(),
			`SELECT count(*) FROM payment_outbox WHERE payload ->> 'payment_id' = $1`, paymentID).Scan(&events)
		if err != nil || events != 1 {
			t.Errorf("events = %d, %v, want 1", events, err)
		}
	}
}
