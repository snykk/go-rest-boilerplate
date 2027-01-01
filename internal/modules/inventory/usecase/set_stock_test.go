package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

// SetStock records a count of a product that exists, announces the product when it became available, and refuses a
// count below 0 before it asks anything.
func TestSetStock(t *testing.T) {
	tCases := []struct {
		name    string
		onHand  int
		mock    func(f *fixture)
		want    usecase.StockView
		wantErr error
	}{
		{
			name:   "a count of a known product is recorded",
			onHand: 5,
			mock: func(f *fixture) {
				f.products.EXPECT().Exists(gomock.Any(), productID).Return(true, nil)
				f.stock.EXPECT().SetOnHand(gomock.Any(), productID, 5).Return(counted(productID, 3, 5, 2), nil)
			},
			want: usecase.StockView{ProductID: productID, OnHand: 5, Reserved: 2, Available: 3},
		},
		{
			name:   "a count that makes the product available announces it",
			onHand: 5,
			mock: func(f *fixture) {
				f.products.EXPECT().Exists(gomock.Any(), productID).Return(true, nil)
				f.stock.EXPECT().SetOnHand(gomock.Any(), productID, 5).Return(counted(productID, 2, 5, 2), nil)
				f.events.EXPECT().StockAvailable(gomock.Any(), contract.StockAvailable{
					EventID:   "id-1",
					ProductID: productID,
					At:        baseTime,
					Available: 3,
				}).Return(nil)
			},
			want: usecase.StockView{ProductID: productID, OnHand: 5, Reserved: 2, Available: 3},
		},
		{
			name:   "a store failure passes through",
			onHand: 5,
			mock: func(f *fixture) {
				f.products.EXPECT().Exists(gomock.Any(), productID).Return(true, nil)
				f.stock.EXPECT().SetOnHand(gomock.Any(), productID, 5).Return(domain.StockUpdate{}, errStoreDown)
			},
			wantErr: errStoreDown,
		},
		{name: "a count below 0 is refused", onHand: -1, mock: func(*fixture) {}, wantErr: domain.ErrInvalidOnHand},
		{
			name:   "an unknown product is not found",
			onHand: 5,
			mock: func(f *fixture) {
				f.products.EXPECT().Exists(gomock.Any(), productID).Return(false, nil)
			},
			wantErr: domain.ErrProductNotFound,
		},
		{
			name:   "a catalog failure passes through",
			onHand: 5,
			mock: func(f *fixture) {
				f.products.EXPECT().Exists(gomock.Any(), productID).Return(false, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.stockUseCase.SetStock(t.Context(), productID, tc.onHand)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("SetStock = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("SetStock = %+v, want %+v", got, tc.want)
			}
		})
	}
}
