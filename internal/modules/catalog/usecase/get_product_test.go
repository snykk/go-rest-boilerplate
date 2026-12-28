package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// Product returns an active product. A deactivated one is not found, as an unknown one is.
func TestProduct(t *testing.T) {
	tCases := []struct {
		name     string
		stored   *domain.Product
		storeErr error
		want     usecase.ProductView
		wantErr  error
	}{
		{name: "an active product is returned", stored: storedProduct(productID, true), want: viewFixture()},
		{
			name:    "a deactivated product is not found",
			stored:  storedProduct(productID, false),
			wantErr: domain.ErrProductNotFound,
		},
		{
			name:     "an unknown product is not found",
			storeErr: domain.ErrProductNotFound,
			wantErr:  domain.ErrProductNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.products.EXPECT().ByID(gomock.Any(), productID).Return(tc.stored, tc.storeErr)

			got, err := f.productUseCase.Product(t.Context(), productID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Product = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("Product = %+v, want %+v", got, tc.want)
			}
		})
	}
}
