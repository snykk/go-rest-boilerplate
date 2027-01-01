package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// ShipOrder ships a paid order and announces it with its tracking. It announces nothing when it ships nothing.
func TestShipOrder(t *testing.T) {
	announced := func(err error) func(f *fixture) {
		return func(f *fixture) {
			f.expectUpdate(orderIn(domain.StatePaid, baseTime))
			f.events.EXPECT().Shipped(gomock.Any(), contract.OrderShipped{
				EventID:   "id-1",
				OrderID:   orderID,
				AccountID: accountID,
				At:        baseTime,
				Tracking:  "JNE 0042",
			}).Return(err)
		}
	}
	tCases := []struct {
		name     string
		mock     func(f *fixture)
		tracking string
		want     error
	}{
		{name: "a paid order", mock: announced(nil), tracking: " JNE 0042"},
		{name: "the event cannot be stored", mock: announced(errStoreDown), tracking: "JNE 0042", want: errStoreDown},
		{
			name:     "an order shipped before",
			mock:     func(f *fixture) { f.expectUpdate(orderIn(domain.StateShipped, baseTime)) },
			tracking: "JNE 0042",
			want:     domain.ErrInvalidTransition,
		},
		{
			name: "no tracking",
			mock: func(f *fixture) { f.expectUpdate(orderIn(domain.StatePaid, baseTime)) },
			want: domain.ErrInvalidTracking,
		},
		{
			name: "an unknown order",
			mock: func(f *fixture) {
				f.orders.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(nil, domain.ErrOrderNotFound)
			},
			tracking: "JNE 0042",
			want:     domain.ErrOrderNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.ShipOrder(t.Context(), orderID, tc.tracking)

			if !errors.Is(err, tc.want) {
				t.Fatalf("ShipOrder = %v, want %v", err, tc.want)
			}
			if tc.want == nil && (got.State != domain.StateShipped || got.Tracking != "JNE 0042") {
				t.Errorf("ShipOrder = %+v, want it shipped as JNE 0042", got)
			}
		})
	}
}
