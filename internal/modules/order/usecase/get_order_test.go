package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// GetOrder shows an order to its customer and to staff; to anyone else it does not exist.
func TestGetOrder(t *testing.T) {
	tCases := []struct {
		name   string
		caller usecase.Caller
		err    error
		want   error
	}{
		{name: "its customer", caller: usecase.Caller{AccountID: accountID}},
		{name: "staff", caller: usecase.Caller{AccountID: "staff-1", Staff: true}},
		{name: "another customer", caller: usecase.Caller{AccountID: "account-2"}, want: domain.ErrOrderNotFound},
		{
			name:   "an unknown order",
			caller: usecase.Caller{AccountID: accountID},
			err:    domain.ErrOrderNotFound,
			want:   domain.ErrOrderNotFound,
		},
		{name: "a store failure", caller: usecase.Caller{AccountID: accountID}, err: errStoreDown, want: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.err != nil {
				f.orders.EXPECT().ByID(gomock.Any(), orderID).Return(nil, tc.err)
			} else {
				f.orders.EXPECT().ByID(gomock.Any(), orderID).
					Return(orderIn(domain.StatePending, baseTime.Add(window)), nil)
			}

			got, err := f.useCase.GetOrder(t.Context(), tc.caller, orderID)

			if !errors.Is(err, tc.want) {
				t.Fatalf("GetOrder = %v, want %v", err, tc.want)
			}
			if tc.want == nil && (got.ID != orderID || got.Total != 5000 || len(got.Lines) != 2) {
				t.Errorf("GetOrder = %+v, want the order", got)
			}
			if tc.want != nil && got.ID != "" {
				t.Errorf("GetOrder = %+v, want none of the order", got)
			}
		})
	}
}
