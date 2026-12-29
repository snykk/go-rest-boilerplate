package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

// Stock returns the counted stock of a product, none for a product never counted, and not found for one that does not
// exist.
func TestStock(t *testing.T) {
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    usecase.StockView
		wantErr error
	}{
		{
			name: "a counted product has its stock, without asking whether it exists",
			mock: func(f *fixture) {
				f.stock.EXPECT().ByProduct(gomock.Any(), productID).
					Return(domain.Stock{ProductID: productID, OnHand: 5, Reserved: 2}, nil)
			},
			want: usecase.StockView{ProductID: productID, OnHand: 5, Reserved: 2, Available: 3},
		},
		{
			name: "a product never counted has none",
			mock: func(f *fixture) {
				f.stock.EXPECT().ByProduct(gomock.Any(), productID).Return(domain.Stock{}, domain.ErrProductNotFound)
				f.products.EXPECT().Exists(gomock.Any(), productID).Return(true, nil)
			},
			want: usecase.StockView{ProductID: productID},
		},
		{
			name: "an unknown product is not found",
			mock: func(f *fixture) {
				f.stock.EXPECT().ByProduct(gomock.Any(), productID).Return(domain.Stock{}, domain.ErrProductNotFound)
				f.products.EXPECT().Exists(gomock.Any(), productID).Return(false, nil)
			},
			wantErr: domain.ErrProductNotFound,
		},
		{
			name: "a store failure passes through",
			mock: func(f *fixture) {
				f.stock.EXPECT().ByProduct(gomock.Any(), productID).Return(domain.Stock{}, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.stockUseCase.Stock(t.Context(), productID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Stock = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("Stock = %+v, want %+v", got, tc.want)
			}
		})
	}
}
