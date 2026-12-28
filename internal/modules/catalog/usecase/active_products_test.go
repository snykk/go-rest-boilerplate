package usecase_test

import (
	"errors"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// ActiveProducts returns the products the store finds active among the IDs, and passes the store's error on.
func TestActiveProducts(t *testing.T) {
	tCases := []struct {
		name     string
		found    []domain.Product
		storeErr error
		want     []usecase.ProductView
	}{
		{
			name:  "the active products are returned",
			found: []domain.Product{*storedProduct(productID, true)},
			want:  []usecase.ProductView{viewFixture()},
		},
		{name: "no active product gives none"},
		{name: "a store failure passes through", storeErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			ids := []string{productID, "product-2"}
			f.products.EXPECT().ActiveByIDs(gomock.Any(), ids).Return(tc.found, tc.storeErr)

			got, err := f.productUseCase.ActiveProducts(t.Context(), ids)

			if !errors.Is(err, tc.storeErr) {
				t.Fatalf("ActiveProducts = %v, want %v", err, tc.storeErr)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("ActiveProducts = %+v, want %+v", got, tc.want)
			}
		})
	}
}
