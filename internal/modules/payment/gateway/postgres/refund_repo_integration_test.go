//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// addPaid stores a payment of the order that was paid under the intent and returns it.
func addPaid(t *testing.T, repo *postgres.PaymentRepo, orderID, intentID string) *domain.Payment {
	t.Helper()
	paymentID := addProcessing(t, repo, newPayment(orderID, id.New(), baseTime), intentID)
	payment, err := repo.Update(t.Context(), paymentID, (*domain.Payment).Succeed)
	if err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	return payment
}

// newRefund is a new refund of all of the payment.
func newRefund(t *testing.T, payment *domain.Payment) *domain.Refund {
	t.Helper()
	refund, err := payment.Refund(id.New(), 2250, "order_cancelled", baseTime)
	if err != nil {
		t.Fatalf("Refund = %v, want nil", err)
	}
	return refund
}

// ByID finds a payment by its ID.
func TestPaymentRepoByID(t *testing.T) {
	repo := postgres.NewPaymentRepo(newPool(t))
	payment := addPaid(t, repo, id.New(), "pi_1").Stored()

	if got, err := repo.ByID(t.Context(), payment.ID); err != nil || got.Stored() != payment {
		t.Errorf("ByID = %+v, %v, want %+v", got, err, payment)
	}
	if _, err := repo.ByID(t.Context(), id.New()); !errors.Is(err, domain.ErrPaymentNotFound) {
		t.Errorf("ByID(unknown) = %v, want %v", err, domain.ErrPaymentNotFound)
	}
}

// Of refunds of one payment opened at the same time, one is stored and all get it.
func TestRefundRepoOpenConcurrently(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewRefundRepo(pool)
	orderID := id.New()
	payment := addPaid(t, postgres.NewPaymentRepo(pool), orderID, "pi_1")
	const refunds = 10
	opened := make(chan string, refunds)

	for range refunds {
		refund := newRefund(t, payment)
		go func() {
			got, err := repo.Open(t.Context(), refund)
			if err != nil {
				t.Errorf("Open = %v, want nil", err)
				opened <- ""
				return
			}
			opened <- got.Stored().ID
		}()
	}

	first := <-opened
	for range refunds - 1 {
		if another := <-opened; another != first {
			t.Errorf("Open = %s and %s, want one refund", first, another)
		}
	}
	if stored, err := repo.ByOrder(t.Context(), orderID); err != nil || len(stored) != 1 {
		t.Errorf("refunds = %d, %v, want 1", len(stored), err)
	}
}

// Update saves what a change does to a refund, and nothing when the change is refused. ByOrder lists the refunds of the
// order's own payments.
func TestRefundRepoUpdate(t *testing.T) {
	pool := newPool(t)
	payments, repo := postgres.NewPaymentRepo(pool), postgres.NewRefundRepo(pool)
	orderID := id.New()
	refund := newRefund(t, addPaid(t, payments, orderID, "pi_1"))
	for _, opened := range []*domain.Refund{refund, newRefund(t, addPaid(t, payments, id.New(), "pi_2"))} {
		if got, err := repo.Open(t.Context(), opened); err != nil || got.Stored() != opened.Stored() {
			t.Fatalf("Open = %+v, %v, want %+v", got, err, opened)
		}
	}
	want := refund.Stored()

	for _, step := range []struct {
		name    string
		change  func(refund *domain.Refund) error
		expect  func(stored *domain.RefundStored)
		wantErr error
	}{
		{
			name:   "given up",
			change: func(refund *domain.Refund) error { return refund.Fail("refused") },
			expect: func(stored *domain.RefundStored) { stored.State, stored.FailureReason = domain.RefundFailed, "refused" },
		},
		{
			name:   "made after all",
			change: func(refund *domain.Refund) error { return refund.Succeed("re_1") },
			expect: func(stored *domain.RefundStored) {
				stored.State, stored.ProviderID, stored.FailureReason = domain.RefundSucceeded, "re_1", ""
			},
		},
		{
			name:    "made again",
			change:  func(refund *domain.Refund) error { return refund.Succeed("re_2") },
			expect:  func(*domain.RefundStored) {},
			wantErr: domain.ErrInvalidTransition,
		},
	} {
		step.expect(&want)
		if _, err := repo.Update(t.Context(), want.ID, step.change); !errors.Is(err, step.wantErr) {
			t.Errorf("%s: Update = %v, want %v", step.name, err, step.wantErr)
		}
		stored, err := repo.ByOrder(t.Context(), orderID)
		if err != nil || len(stored) != 1 || stored[0].Stored() != want {
			t.Errorf("%s: refunds = %+v, %v, want %+v alone", step.name, stored, err, want)
		}
	}
}
