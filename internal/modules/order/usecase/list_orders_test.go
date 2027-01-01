package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// ListOrders asks for the customer's own orders, or for everyone's for staff, in the state asked for and within the
// page bounds.
func TestListOrders(t *testing.T) {
	customer := usecase.Caller{AccountID: accountID}
	tCases := []struct {
		name   string
		caller usecase.Caller
		input  usecase.ListInput
		want   usecase.OrderQuery
	}{
		{
			name:   "a customer's default page",
			caller: customer,
			want:   usecase.OrderQuery{AccountID: accountID, Limit: 2},
		},
		{
			name:   "a page asked for",
			caller: customer,
			input:  usecase.ListInput{State: domain.StateShipped, Limit: 3, Offset: 6},
			want:   usecase.OrderQuery{AccountID: accountID, State: domain.StateShipped, Limit: 3, Offset: 6},
		},
		{
			name:   "a page over the maximum",
			caller: customer,
			input:  usecase.ListInput{Limit: 50, Offset: -1},
			want:   usecase.OrderQuery{AccountID: accountID, Limit: 5},
		},
		{
			name:   "staff",
			caller: usecase.Caller{AccountID: "staff-1", Staff: true},
			input:  usecase.ListInput{State: domain.StatePaid},
			want:   usecase.OrderQuery{State: domain.StatePaid, Limit: 2},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			stored := []domain.Order{*orderIn(domain.StatePending, baseTime.Add(window))}
			f.orders.EXPECT().List(gomock.Any(), tc.want).Return(stored, 7, nil)

			got, err := f.useCase.ListOrders(t.Context(), tc.caller, tc.input)
			if err != nil {
				t.Fatalf("ListOrders = %v, want nil", err)
			}

			if len(got.Items) != 1 || got.Items[0].ID != orderID {
				t.Errorf("items = %+v, want the stored order", got.Items)
			}
			if got.Total != 7 || got.Limit != tc.want.Limit || got.Offset != tc.want.Offset {
				t.Errorf("page = total %d, limit %d, offset %d, want 7, %d, %d",
					got.Total, got.Limit, got.Offset, tc.want.Limit, tc.want.Offset)
			}
		})
	}
}

// ListOrders returns the store's error.
func TestListOrdersFailure(t *testing.T) {
	f := newFixture(t)
	f.orders.EXPECT().List(gomock.Any(), usecase.OrderQuery{AccountID: accountID, Limit: 2}).Return(nil, 0, errStoreDown)

	_, err := f.useCase.ListOrders(t.Context(), usecase.Caller{AccountID: accountID}, usecase.ListInput{})

	if !errors.Is(err, errStoreDown) {
		t.Errorf("ListOrders = %v, want %v", err, errStoreDown)
	}
}
