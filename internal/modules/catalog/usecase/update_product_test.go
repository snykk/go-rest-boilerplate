package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// UpdateProduct replaces the details of a product at the current time, active or not, and turns it on or off only when
// it is told to. It saves nothing when a part is refused, and passes the store's errors on.
func TestUpdateProduct(t *testing.T) {
	on, off := true, false
	cheaper := inputWith(func(input *usecase.ProductInput) { input.Price = 990 })
	updated := func(active bool) usecase.ProductView {
		return viewWith(func(view *usecase.ProductView) {
			view.Price, view.Active, view.UpdatedAt = 990, active, baseTime
		})
	}
	tCases := []struct {
		name    string
		input   usecase.ProductInput
		active  *bool
		mock    func(f *fixture)
		want    usecase.ProductView
		wantErr error
	}{
		{
			name:  "an active product stays active",
			input: cheaper,
			mock:  func(f *fixture) { f.expectUpdate(storedProduct(productID, true)) },
			want:  updated(true),
		},
		{
			name:  "a deactivated product stays out of the catalog",
			input: cheaper,
			mock:  func(f *fixture) { f.expectUpdate(storedProduct(productID, false)) },
			want:  updated(false),
		},
		{
			name:   "a deactivated product is brought back",
			input:  cheaper,
			active: &on,
			mock:   func(f *fixture) { f.expectUpdate(storedProduct(productID, false)) },
			want:   updated(true),
		},
		{
			name:   "an active product is taken out",
			input:  cheaper,
			active: &off,
			mock:   func(f *fixture) { f.expectUpdate(storedProduct(productID, true)) },
			want:   updated(false),
		},
		{
			name:    "a malformed SKU is refused",
			input:   inputWith(func(input *usecase.ProductInput) { input.SKU = "mug 1" }),
			mock:    func(f *fixture) { f.expectUpdate(storedProduct(productID, true)) },
			wantErr: domain.ErrInvalidSKU,
		},
		{
			name:  "an unknown product is not found",
			input: cheaper,
			mock: func(f *fixture) {
				f.products.EXPECT().Update(gomock.Any(), productID, gomock.Any()).Return(nil, domain.ErrProductNotFound)
			},
			wantErr: domain.ErrProductNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.productUseCase.UpdateProduct(t.Context(), productID, tc.input, tc.active)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("UpdateProduct = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("UpdateProduct = %+v, want %+v", got, tc.want)
			}
		})
	}
}
