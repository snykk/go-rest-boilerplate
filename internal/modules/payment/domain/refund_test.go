package domain_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// Only a payment that succeeded can be refunded, and with no more than was paid.
func TestPaymentRefund(t *testing.T) {
	tCases := []struct {
		name    string
		state   domain.State
		amount  int64
		wantErr error
	}{
		{name: "all of a paid payment", state: domain.StateSucceeded, amount: 2250},
		{name: "nothing of it", state: domain.StateSucceeded, amount: 0},
		{name: "more than was paid", state: domain.StateSucceeded, amount: 2251, wantErr: domain.ErrNotRefundable},
		{name: "less than nothing", state: domain.StateSucceeded, amount: -1, wantErr: domain.ErrNotRefundable},
		{name: "a payment that waits", state: domain.StateProcessing, amount: 2250, wantErr: domain.ErrNotRefundable},
		{name: "a failed payment", state: domain.StateFailed, amount: 2250, wantErr: domain.ErrNotRefundable},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			payment := domain.RestorePayment(domain.PaymentStored{
				ID:       "payment-1",
				Amount:   2250,
				Currency: "USD",
				State:    tc.state,
			})

			refund, err := payment.Refund("refund-1", tc.amount, "order_cancelled", baseTime)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Refund = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			want := domain.RefundStored{
				ID:        "refund-1",
				PaymentID: "payment-1",
				Amount:    tc.amount,
				Currency:  "USD",
				Reason:    "order_cancelled",
				State:     domain.RefundPending,
				CreatedAt: baseTime,
			}
			if got := refund.Stored(); got != want {
				t.Errorf("Refund = %+v, want %+v", got, want)
			}
		})
	}
}

// A refund succeeds or fails, and one that failed can still succeed. One that succeeded never changes.
func TestRefundTransitions(t *testing.T) {
	pending := domain.RefundStored{ID: "refund-1", State: domain.RefundPending}
	succeeded := domain.RefundStored{ID: "refund-1", State: domain.RefundSucceeded, ProviderID: "re_1"}
	failed := domain.RefundStored{ID: "refund-1", State: domain.RefundFailed, FailureReason: "refused"}
	succeed := func(refund *domain.Refund) error { return refund.Succeed("re_1") }
	fail := func(refund *domain.Refund) error { return refund.Fail("refused") }
	tCases := []struct {
		name    string
		from    domain.RefundStored
		change  func(refund *domain.Refund) error
		want    domain.RefundStored
		wantErr error
	}{
		{name: "a pending refund succeeds", from: pending, change: succeed, want: succeeded},
		{name: "a pending refund fails", from: pending, change: fail, want: failed},
		{name: "a failed refund succeeds", from: failed, change: succeed, want: succeeded},
		{name: "a failed refund fails", from: failed, change: fail, want: failed, wantErr: domain.ErrInvalidTransition},
		{
			name:    "a succeeded refund succeeds",
			from:    succeeded,
			change:  succeed,
			want:    succeeded,
			wantErr: domain.ErrInvalidTransition,
		},
		{name: "a succeeded refund fails", from: succeeded, change: fail, want: succeeded, wantErr: domain.ErrInvalidTransition},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			refund := domain.RestoreRefund(tc.from)
			err := tc.change(refund)
			if !errors.Is(err, tc.wantErr) || refund.Stored() != tc.want {
				t.Errorf("refund = %+v, %v, want %+v, %v", refund.Stored(), err, tc.want, tc.wantErr)
			}
		})
	}
}
