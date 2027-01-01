//go:build integration

package postgres_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Open stores the first payment of an order and gives it back to those that follow, until it has failed.
func TestPaymentRepoOpen(t *testing.T) {
	repo := postgres.NewPaymentRepo(newPool(t))
	orderID, accountID := id.New(), id.New()
	first, second := newPayment(orderID, accountID, baseTime), newPayment(orderID, accountID, baseTime.Add(time.Minute))
	open := func(step string, payment *domain.Payment, want domain.PaymentStored) {
		t.Helper()
		got, err := repo.Open(t.Context(), payment)
		if err != nil {
			t.Fatalf("%s: Open = %v, want nil", step, err)
		}
		if got.Stored() != want {
			t.Errorf("%s: Open = %+v, want %+v", step, got.Stored(), want)
		}
	}

	open("the first", first, first.Stored())
	open("a second beside it", second, first.Stored())
	other := newPayment(id.New(), accountID, baseTime)
	open("one of another order", other, other.Stored())

	for _, change := range []func(payment *domain.Payment) error{
		func(payment *domain.Payment) error { return payment.Process("pi_1", "http://pay.test/pi_1", baseTime) },
		decline,
	} {
		if _, err := repo.Update(t.Context(), first.Stored().ID, change); err != nil {
			t.Fatalf("Update = %v, want nil", err)
		}
	}
	open("a second after it failed", second, second.Stored())
}

// Of payments of one order opened at the same time, one is stored and all get it.
func TestPaymentRepoOpenConcurrently(t *testing.T) {
	repo := postgres.NewPaymentRepo(newPool(t))
	orderID, accountID := id.New(), id.New()
	const payments = 10
	opened := make(chan string, payments)

	for range payments {
		go func() {
			payment, err := repo.Open(t.Context(), newPayment(orderID, accountID, baseTime))
			if err != nil {
				t.Errorf("Open = %v, want nil", err)
				opened <- ""
				return
			}
			opened <- payment.Stored().ID
		}()
	}

	first := <-opened
	for range payments - 1 {
		if another := <-opened; another != first {
			t.Errorf("Open = %s and %s, want one payment", first, another)
		}
	}
	if stored, err := repo.ByOrder(t.Context(), orderID, ""); err != nil || len(stored) != 1 {
		t.Errorf("payments = %d, %v, want 1", len(stored), err)
	}
}

// ByIntent finds a payment by the provider's name for it. A payment without one is never found.
func TestPaymentRepoByIntent(t *testing.T) {
	repo := postgres.NewPaymentRepo(newPool(t))
	paymentID := addProcessing(t, repo, newPayment(id.New(), id.New(), baseTime), "pi_1")
	if _, err := repo.Open(t.Context(), newPayment(id.New(), id.New(), baseTime)); err != nil {
		t.Fatalf("Open = %v, want nil", err)
	}

	got, err := repo.ByIntent(t.Context(), "pi_1")
	if err != nil || got.Stored().ID != paymentID || got.Stored().ConfirmURL != "http://pay.test/pi_1" {
		t.Errorf("ByIntent = %+v, %v, want the payment %s", got, err, paymentID)
	}
	for _, unknown := range []string{"pi_2", ""} {
		if _, err := repo.ByIntent(t.Context(), unknown); !errors.Is(err, domain.ErrPaymentNotFound) {
			t.Errorf("ByIntent(%q) = %v, want %v", unknown, err, domain.ErrPaymentNotFound)
		}
	}
}

// ByOrder lists the payments of an order, newest first, for its account or for everyone.
func TestPaymentRepoByOrder(t *testing.T) {
	repo := postgres.NewPaymentRepo(newPool(t))
	orderID, accountID := id.New(), id.New()
	failed := addProcessing(t, repo, newPayment(orderID, accountID, baseTime), "pi_1")
	if _, err := repo.Update(t.Context(), failed, decline); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	latest := addProcessing(t, repo, newPayment(orderID, accountID, baseTime.Add(time.Minute)), "pi_2")
	addProcessing(t, repo, newPayment(id.New(), accountID, baseTime), "pi_3")

	tCases := []struct {
		name    string
		account string
		want    []string
	}{
		{name: "for the account", account: accountID, want: []string{latest, failed}},
		{name: "for everyone", want: []string{latest, failed}},
		{name: "for another account", account: id.New()},
	}
	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			payments, err := repo.ByOrder(t.Context(), orderID, tc.account)

			var got []string
			for _, payment := range payments {
				got = append(got, payment.Stored().ID)
			}
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("ByOrder = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}

// Update saves what a change does to a payment, and nothing when the change is refused.
func TestPaymentRepoUpdate(t *testing.T) {
	repo := postgres.NewPaymentRepo(newPool(t))
	payment := newPayment(id.New(), id.New(), baseTime)
	paymentID := addProcessing(t, repo, payment, "pi_1")
	want := payment.Stored()
	want.State, want.IntentID, want.ConfirmURL = domain.StateFailed, "pi_1", "http://pay.test/pi_1"
	want.FailureReason, want.CheckAt = "card_declined", baseTime.Add(reconcileAfter)

	updated, err := repo.Update(t.Context(), paymentID, decline)
	if err != nil || updated.Stored() != want {
		t.Fatalf("Update = %+v, %v, want %+v", updated, err, want)
	}
	_, err = repo.Update(t.Context(), paymentID, (*domain.Payment).Succeed)
	if !errors.Is(err, domain.ErrInvalidTransition) {
		t.Errorf("Update again = %v, want %v", err, domain.ErrInvalidTransition)
	}
	if stored, err := repo.ByIntent(t.Context(), "pi_1"); err != nil || stored.Stored() != want {
		t.Errorf("stored = %+v, %v, want %+v", stored, err, want)
	}
	if _, err := repo.Update(t.Context(), id.New(), decline); !errors.Is(err, domain.ErrPaymentNotFound) {
		t.Errorf("Update(unknown) = %v, want %v", err, domain.ErrPaymentNotFound)
	}
}

// Unsettled lists the processing payments whose time to be asked about has come, the longest due first, and no more
// than asked for.
func TestPaymentRepoUnsettled(t *testing.T) {
	repo := postgres.NewPaymentRepo(newPool(t))
	add := func(createdAt time.Time, intentID string) string {
		t.Helper()
		return addProcessing(t, repo, newPayment(id.New(), id.New(), createdAt), intentID)
	}
	second, first := add(baseTime.Add(time.Minute), "pi_2"), add(baseTime, "pi_1")
	add(baseTime.Add(time.Hour), "pi_later")
	if _, err := repo.Update(t.Context(), add(baseTime, "pi_failed"), decline); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	if _, err := repo.Open(t.Context(), newPayment(id.New(), id.New(), baseTime)); err != nil {
		t.Fatalf("Open = %v, want nil", err)
	}

	secondDue := baseTime.Add(time.Minute + reconcileAfter)
	tCases := []struct {
		name  string
		now   time.Time
		limit int
		want  []string
	}{
		{name: "before any is due", now: baseTime, limit: 10},
		{name: "two are due", now: secondDue, limit: 10, want: []string{first, second}},
		{name: "a moment before the second is", now: secondDue.Add(-time.Second), limit: 10, want: []string{first}},
		{name: "one is asked for", now: secondDue, limit: 1, want: []string{first}},
	}
	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.Unsettled(t.Context(), tc.now, tc.limit)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("Unsettled = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}
