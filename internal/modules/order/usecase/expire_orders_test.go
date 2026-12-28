package usecase_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// ExpireOrders cancels each order still pending past its time and announces it. One that changed since it was listed is
// left alone.
func TestExpireOrders(t *testing.T) {
	tCases := []struct {
		name  string
		order *domain.Order
		want  int
	}{
		{name: "an order nobody paid", order: orderIn(domain.StatePending, baseTime), want: 1},
		{name: "one cancelled meanwhile", order: orderIn(domain.StateCancelled, baseTime)},
		{name: "one whose time is not over", order: orderIn(domain.StatePending, baseTime.Add(time.Second))},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.orders.EXPECT().Expired(gomock.Any(), baseTime, 500).Return([]string{orderID}, nil)
			f.expectUpdate(tc.order)
			if tc.want == 1 {
				f.events.EXPECT().Cancelled(gomock.Any(), contract.OrderCancelled{
					EventID:   "id-1",
					OrderID:   orderID,
					AccountID: accountID,
					At:        baseTime,
					Reason:    contract.ReasonExpired,
				}).Return(nil)
			}

			got, err := f.useCase.ExpireOrders(t.Context())

			if err != nil || got != tc.want {
				t.Errorf("ExpireOrders = %d, %v, want %d, nil", got, err, tc.want)
			}
		})
	}
}

// An order that fails does not keep the ones after it from expiring, and its error is returned with their number.
func TestExpireOrdersFailure(t *testing.T) {
	f := newFixture(t)
	f.orders.EXPECT().Expired(gomock.Any(), baseTime, 500).Return([]string{"broken", orderID}, nil)
	f.orders.EXPECT().Update(gomock.Any(), "broken", gomock.Any()).Return(nil, errStoreDown)
	f.expectUpdate(orderIn(domain.StatePending, baseTime))
	f.events.EXPECT().Cancelled(gomock.Any(), gomock.Any()).Return(nil)

	if got, err := f.useCase.ExpireOrders(t.Context()); got != 1 || !errors.Is(err, errStoreDown) {
		t.Errorf("ExpireOrders = %d, %v, want 1, %v", got, err, errStoreDown)
	}
}

// ExpireOrders returns the store's error when it cannot list the orders, and an order whose unit of work does not
// commit is not counted.
func TestExpireOrdersStoreDown(t *testing.T) {
	tCases := []struct {
		name string
		mock func(f *fixture)
	}{
		{
			name: "the list fails",
			mock: func(f *fixture) {
				f.orders.EXPECT().Expired(gomock.Any(), baseTime, 500).Return(nil, errStoreDown)
			},
		},
		{
			name: "the commit fails",
			mock: func(f *fixture) {
				f.orders.EXPECT().Expired(gomock.Any(), baseTime, 500).Return([]string{orderID}, nil)
				f.expectUpdate(orderIn(domain.StatePending, baseTime))
				f.events.EXPECT().Cancelled(gomock.Any(), gomock.Any()).Return(nil)
				f.unit.fail = errStoreDown
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if got, err := f.useCase.ExpireOrders(t.Context()); got != 0 || !errors.Is(err, errStoreDown) {
				t.Errorf("ExpireOrders = %d, %v, want 0, %v", got, err, errStoreDown)
			}
		})
	}
}
