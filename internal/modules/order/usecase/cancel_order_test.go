package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// CancelOrder cancels a pending order for its customer or for staff and announces it with who did. It announces nothing
// when it cancels nothing.
func TestCancelOrder(t *testing.T) {
	customer := usecase.Caller{AccountID: accountID}
	tCases := []struct {
		name       string
		caller     usecase.Caller
		state      domain.State
		announce   error
		wantReason string // "" means no event
		want       error
	}{
		{name: "its customer", caller: customer, state: domain.StatePending, wantReason: contract.ReasonCustomer},
		{
			name:       "staff",
			caller:     usecase.Caller{AccountID: "staff-1", Staff: true},
			state:      domain.StatePending,
			wantReason: contract.ReasonStaff,
		},
		{
			name:   "another customer",
			caller: usecase.Caller{AccountID: "account-2"},
			state:  domain.StatePending,
			want:   domain.ErrOrderNotFound,
		},
		{
			name:   "an order cancelled before",
			caller: customer,
			state:  domain.StateCancelled,
			want:   domain.ErrInvalidTransition,
		},
		{
			name:       "the event cannot be stored",
			caller:     customer,
			state:      domain.StatePending,
			announce:   errStoreDown,
			wantReason: contract.ReasonCustomer,
			want:       errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.expectUpdate(orderIn(tc.state, baseTime.Add(window)))
			if tc.wantReason != "" {
				f.events.EXPECT().Cancelled(gomock.Any(), contract.OrderCancelled{
					EventID:   "id-1",
					OrderID:   orderID,
					AccountID: accountID,
					At:        baseTime,
					Reason:    tc.wantReason,
				}).Return(tc.announce)
			}

			got, err := f.useCase.CancelOrder(t.Context(), tc.caller, orderID)

			if !errors.Is(err, tc.want) {
				t.Fatalf("CancelOrder = %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				return
			}
			entry := domain.HistoryEntry{State: domain.StateCancelled, Note: tc.wantReason, At: baseTime}
			if got.State != domain.StateCancelled || got.History[len(got.History)-1] != entry {
				t.Errorf("CancelOrder = %+v, want it cancelled with %+v last", got, entry)
			}
		})
	}
}
