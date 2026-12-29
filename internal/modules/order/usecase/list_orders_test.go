package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// ListOrders asks for the customer's own orders, or for everyone's for staff, within the page bounds.
func TestListOrders(t *testing.T) {
	customer := usecase.Caller{AccountID: accountID}
	tCases := []struct {
		name        string
		caller      usecase.Caller
		limit       int
		offset      int
		wantAccount string
		wantLimit   int
		wantOffset  int
	}{
		{name: "a customer's default page", caller: customer, wantAccount: accountID, wantLimit: 2},
		{
			name:        "a page asked for",
			caller:      customer,
			limit:       3,
			offset:      6,
			wantAccount: accountID,
			wantLimit:   3,
			wantOffset:  6,
		},
		{name: "a page over the maximum", caller: customer, limit: 50, offset: -1, wantAccount: accountID, wantLimit: 5},
		{name: "staff", caller: usecase.Caller{AccountID: "staff-1", Staff: true}, wantLimit: 2},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			stored := []domain.Order{*orderIn(domain.StatePending, baseTime.Add(window))}
			f.orders.EXPECT().List(gomock.Any(), tc.wantAccount, tc.wantLimit, tc.wantOffset).Return(stored, 7, nil)

			got, err := f.useCase.ListOrders(t.Context(), tc.caller, tc.limit, tc.offset)
			if err != nil {
				t.Fatalf("ListOrders = %v, want nil", err)
			}

			if len(got.Items) != 1 || got.Items[0].ID != orderID {
				t.Errorf("items = %+v, want the stored order", got.Items)
			}
			if got.Total != 7 || got.Limit != tc.wantLimit || got.Offset != tc.wantOffset {
				t.Errorf("page = total %d, limit %d, offset %d, want 7, %d, %d",
					got.Total, got.Limit, got.Offset, tc.wantLimit, tc.wantOffset)
			}
		})
	}
}

// ListOrders returns the store's error.
func TestListOrdersFailure(t *testing.T) {
	f := newFixture(t)
	f.orders.EXPECT().List(gomock.Any(), accountID, 2, 0).Return(nil, 0, errStoreDown)

	_, err := f.useCase.ListOrders(t.Context(), usecase.Caller{AccountID: accountID}, 0, 0)

	if !errors.Is(err, errStoreDown) {
		t.Errorf("ListOrders = %v, want %v", err, errStoreDown)
	}
}
