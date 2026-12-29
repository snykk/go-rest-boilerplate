package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Reserve stores a held reservation of the items, refuses one of nothing before it reaches the store, and passes on
// which products lack stock.
func TestReserve(t *testing.T) {
	items := []domain.Item{{ProductID: productID, Quantity: 2}}
	short := &contract.OutOfStockError{ProductIDs: []string{productID}}
	storeReturns := func(err error) func(f *fixture) {
		return func(f *fixture) {
			f.reservations.EXPECT().Create(gomock.Any(), reservationIn(domain.StateHeld)).Return(err)
		}
	}
	tCases := []struct {
		name    string
		items   []domain.Item
		mock    func(f *fixture)
		wantErr error
	}{
		{name: "the items are held", items: items, mock: storeReturns(nil)},
		{name: "no item is refused", mock: func(*fixture) {}, wantErr: domain.ErrInvalidReservation},
		{name: "products that lack stock are named", items: items, mock: storeReturns(short), wantErr: short},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			err := f.reservationUseCase.Reserve(t.Context(), orderID, tc.items, baseTime)

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("Reserve = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
