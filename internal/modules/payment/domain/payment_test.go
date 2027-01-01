package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

// A new payment is created at now, unknown to the provider.
func TestNewPayment(t *testing.T) {
	got := domain.NewPayment(domain.Draft{
		ID:        "payment-1",
		OrderID:   "order-1",
		AccountID: "account-1",
		Amount:    2250,
		Currency:  "USD",
	}, baseTime).Stored()

	want := domain.PaymentStored{
		ID:        "payment-1",
		OrderID:   "order-1",
		AccountID: "account-1",
		Amount:    2250,
		Currency:  "USD",
		State:     domain.StateCreated,
		CreatedAt: baseTime,
		CheckAt:   baseTime,
	}
	if got != want {
		t.Errorf("NewPayment = %+v, want %+v", got, want)
	}
}

// A payment goes from created to processing to succeeded or failed, and never back.
func TestPaymentTransitions(t *testing.T) {
	checkAt := baseTime.Add(2 * time.Minute)
	process := func(payment *domain.Payment) error { return payment.Process("pi_1", "http://pay.test/pi_1", checkAt) }
	fail := func(payment *domain.Payment) error { return payment.Fail("card_declined") }
	created := domain.PaymentStored{ID: "payment-1", State: domain.StateCreated}
	processing := domain.PaymentStored{
		ID:         "payment-1",
		State:      domain.StateProcessing,
		IntentID:   "pi_1",
		ConfirmURL: "http://pay.test/pi_1",
		CheckAt:    checkAt,
	}
	settledIn := func(state domain.State, reason string) domain.PaymentStored {
		settled := processing
		settled.State, settled.FailureReason = state, reason
		return settled
	}
	succeeded, failed := settledIn(domain.StateSucceeded, ""), settledIn(domain.StateFailed, "card_declined")
	tCases := []struct {
		name    string
		from    domain.PaymentStored
		change  func(payment *domain.Payment) error
		want    domain.PaymentStored
		wantErr error
	}{
		{name: "the provider takes a created payment", from: created, change: process, want: processing},
		{name: "it takes the same one again", from: processing, change: process, want: processing},
		{
			name:    "it takes the payment as another intent",
			from:    processing,
			change:  func(payment *domain.Payment) error { return payment.Process("pi_2", "http://pay.test/pi_2", checkAt) },
			want:    processing,
			wantErr: domain.ErrInvalidTransition,
		},
		{
			name:    "it takes a settled payment",
			from:    failed,
			change:  process,
			want:    failed,
			wantErr: domain.ErrInvalidTransition,
		},
		{name: "a processing payment succeeds", from: processing, change: (*domain.Payment).Succeed, want: succeeded},
		{name: "a processing payment fails", from: processing, change: fail, want: failed},
		{
			name:    "a created payment succeeds",
			from:    created,
			change:  (*domain.Payment).Succeed,
			want:    created,
			wantErr: domain.ErrInvalidTransition,
		},
		{
			name:    "a succeeded payment fails",
			from:    succeeded,
			change:  fail,
			want:    succeeded,
			wantErr: domain.ErrInvalidTransition,
		},
		{
			name:    "a failed payment succeeds",
			from:    failed,
			change:  (*domain.Payment).Succeed,
			want:    failed,
			wantErr: domain.ErrInvalidTransition,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			payment := domain.RestorePayment(tc.from)

			err := tc.change(payment)

			if !errors.Is(err, tc.wantErr) || payment.Stored() != tc.want {
				t.Errorf("payment = %+v, %v, want %+v, %v", payment.Stored(), err, tc.want, tc.wantErr)
			}
		})
	}
}

// Postpone puts the next question about a processing payment off by a quarter of its age, and by the least wait it is
// given at least.
func TestPaymentPostpone(t *testing.T) {
	const after = 2 * time.Minute
	tCases := []struct {
		name    string
		state   domain.State
		age     time.Duration
		want    time.Duration // from now to the next question
		wantErr error
	}{
		{name: "a young payment", state: domain.StateProcessing, age: 2 * time.Minute, want: after},
		{name: "one whose quarter is the least wait", state: domain.StateProcessing, age: 8 * time.Minute, want: after},
		{name: "one past the payment window", state: domain.StateProcessing, age: 16 * time.Minute, want: 4 * time.Minute},
		{name: "an abandoned one", state: domain.StateProcessing, age: 40 * time.Hour, want: 10 * time.Hour},
		{name: "a settled one", state: domain.StateSucceeded, wantErr: domain.ErrInvalidTransition},
		{name: "one the provider does not know yet", state: domain.StateCreated, wantErr: domain.ErrInvalidTransition},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			payment := domain.RestorePayment(domain.PaymentStored{
				State:     tc.state,
				CreatedAt: baseTime.Add(-tc.age),
				CheckAt:   baseTime,
			})

			err := payment.Postpone(baseTime, after)

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("Postpone = %v, want %v", err, tc.wantErr)
			}
			if got := payment.Stored().CheckAt.Sub(baseTime); got != tc.want {
				t.Errorf("next question in %v, want %v", got, tc.want)
			}
		})
	}
}
