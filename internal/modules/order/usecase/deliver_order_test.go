package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// DeliverOrder delivers a shipped order and announces it with its lines. It announces nothing when it delivers nothing.
func TestDeliverOrder(t *testing.T) {
	announced := func(err error) func(f *fixture) {
		return func(f *fixture) {
			f.expectUpdate(orderIn(domain.StateShipped, baseTime))
			f.events.EXPECT().Delivered(gomock.Any(), contract.OrderDelivered{
				EventID:   "id-1",
				OrderID:   orderID,
				AccountID: accountID,
				At:        baseTime,
				Lines: []contract.Line{
					{ProductID: "mug", Quantity: 2, UnitPrice: 1250},
					{ProductID: "teapot", Quantity: 1, UnitPrice: 2500},
				},
			}).Return(err)
		}
	}
	tCases := []struct {
		name string
		mock func(f *fixture)
		want error
	}{
		{name: "a shipped order", mock: announced(nil)},
		{name: "the event cannot be stored", mock: announced(errStoreDown), want: errStoreDown},
		{
			name: "an order that was not shipped",
			mock: func(f *fixture) { f.expectUpdate(orderIn(domain.StatePaid, baseTime)) },
			want: domain.ErrInvalidTransition,
		},
		{
			name: "an unknown order",
			mock: func(f *fixture) {
				f.orders.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(nil, domain.ErrOrderNotFound)
			},
			want: domain.ErrOrderNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.DeliverOrder(t.Context(), orderID)

			if !errors.Is(err, tc.want) {
				t.Fatalf("DeliverOrder = %v, want %v", err, tc.want)
			}
			if tc.want == nil && got.State != domain.StateDelivered {
				t.Errorf("DeliverOrder = %+v, want it delivered", got)
			}
		})
	}
}
