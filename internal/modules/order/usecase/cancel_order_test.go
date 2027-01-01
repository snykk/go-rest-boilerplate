package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// CancelOrder cancels a pending order for its customer or for staff and announces it with who did, and requests the
// refund of a paid one. It announces nothing when it cancels nothing.
func TestCancelOrder(t *testing.T) {
	customer, staff := usecase.Caller{AccountID: accountID}, usecase.Caller{AccountID: "staff-1", Staff: true}
	cancelled := func(reason string, err error) func(f *fixture) {
		return func(f *fixture) {
			f.events.EXPECT().Cancelled(gomock.Any(), contract.OrderCancelled{
				EventID:   "id-1",
				OrderID:   orderID,
				AccountID: accountID,
				At:        baseTime,
				Reason:    reason,
			}).Return(err)
		}
	}
	refundRequested := func(reason string, err error) func(f *fixture) {
		return func(f *fixture) {
			f.events.EXPECT().RefundRequested(gomock.Any(), contract.OrderRefundRequested{
				EventID:   "id-1",
				OrderID:   orderID,
				PaymentID: "payment-1",
				At:        baseTime,
				Amount:    5000,
				Currency:  "USD",
				Reason:    reason,
			}).Return(err)
		}
	}
	tCases := []struct {
		name      string
		caller    usecase.Caller
		state     domain.State
		announced func(f *fixture) // nil means no event
		want      error
		wantEntry domain.HistoryEntry
	}{
		{
			name:      "its customer",
			caller:    customer,
			state:     domain.StatePending,
			announced: cancelled("customer", nil),
			wantEntry: domain.HistoryEntry{State: domain.StateCancelled, Note: "customer", At: baseTime},
		},
		{
			name:      "staff",
			caller:    staff,
			state:     domain.StatePending,
			announced: cancelled("staff", nil),
			wantEntry: domain.HistoryEntry{State: domain.StateCancelled, Note: "staff", At: baseTime},
		},
		{
			name:      "a paid order, by its customer",
			caller:    customer,
			state:     domain.StatePaid,
			announced: refundRequested("customer", nil),
			wantEntry: domain.HistoryEntry{State: domain.StateRefundPending, Note: "customer", At: baseTime},
		},
		{
			name:      "a paid order, by staff",
			caller:    staff,
			state:     domain.StatePaid,
			announced: refundRequested("staff", nil),
			wantEntry: domain.HistoryEntry{State: domain.StateRefundPending, Note: "staff", At: baseTime},
		},
		{
			name:   "another customer",
			caller: usecase.Caller{AccountID: "account-2"},
			state:  domain.StatePaid,
			want:   domain.ErrOrderNotFound,
		},
		{name: "a shipped order", caller: staff, state: domain.StateShipped, want: domain.ErrInvalidTransition},
		{name: "a delivered order", caller: staff, state: domain.StateDelivered, want: domain.ErrInvalidTransition},
		{
			name:   "an order cancelled before",
			caller: customer,
			state:  domain.StateCancelled,
			want:   domain.ErrInvalidTransition,
		},
		{
			name:   "a paid order cancelled before",
			caller: customer,
			state:  domain.StateRefundPending,
			want:   domain.ErrInvalidTransition,
		},
		{name: "a refunded order", caller: customer, state: domain.StateRefunded, want: domain.ErrInvalidTransition},
		{
			name:      "the event cannot be stored",
			caller:    customer,
			state:     domain.StatePending,
			announced: cancelled("customer", errStoreDown),
			want:      errStoreDown,
		},
		{
			name:      "the refund cannot be requested",
			caller:    customer,
			state:     domain.StatePaid,
			announced: refundRequested("customer", errStoreDown),
			want:      errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.expectUpdate(orderIn(tc.state, baseTime.Add(window)))
			if tc.announced != nil {
				tc.announced(f)
			}

			got, err := f.useCase.CancelOrder(t.Context(), tc.caller, orderID)

			if !errors.Is(err, tc.want) {
				t.Fatalf("CancelOrder = %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				return
			}
			if got.State != tc.wantEntry.State || got.History[len(got.History)-1] != tc.wantEntry {
				t.Errorf("CancelOrder = %+v, want it with %+v last", got, tc.wantEntry)
			}
		})
	}
}
