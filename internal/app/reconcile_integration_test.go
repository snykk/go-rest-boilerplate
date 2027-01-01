//go:build integration

package app_test

import (
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
)

// letReconcile makes every payment due to be asked about.
func (s *shop) letReconcile(t *testing.T) {
	t.Helper()
	if _, err := s.deps.Pool.Exec(t.Context(), `UPDATE payments SET check_at = now() - interval '1 second'`); err != nil {
		t.Fatalf("let payments be asked about = %v, want nil", err)
	}
}

// A payment whose webhook never comes is settled by asking the provider, once it had its time to call, and its order is
// paid as by a webhook. One the buyer has not confirmed waits on.
func TestServiceReconcilesPayments(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug, orderID := s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")

	s.letReconcile(t)
	s.runJob(t, "payment.reconcile")
	s.wantPayments(t, s.ada.token, orderID, "before the buyer confirms", "processing")

	provider.confirmSilently(t, payment, fakepay.TokenSilent)
	s.runJob(t, "payment.reconcile")
	s.wantPayments(t, s.ada.token, orderID, "before the payment is due again", "processing")

	s.letReconcile(t)
	s.runJob(t, "payment.reconcile")
	s.runJob(t, "payment.reconcile")
	s.settle(t)

	s.wantPayments(t, s.ada.token, orderID, "after the reconciliation", "succeeded")
	s.wantEvents(t, "payment_outbox", "after the reconciliation", "payment.succeeded")
	s.wantHistory(t, orderID, "after the reconciliation", "pending", "paid")
	s.wantHeld(t, orderID, "after the reconciliation", "committed", "redeemed")
	s.wantAvailable(t, mug, "after the reconciliation", 5)
	s.wantMailed(t, "ada@example.com", "notification.order_confirmation", "after the reconciliation", 1)
}
