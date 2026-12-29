package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// CreateProduct stores a valid product, active and priced in the store's currency, under a new ID. It refuses an
// invalid one before it reaches the store, and passes the store's errors on.
func TestCreateProduct(t *testing.T) {
	created := viewWith(func(view *usecase.ProductView) {
		view.ID, view.CreatedAt, view.UpdatedAt = "id-1", baseTime, baseTime
	})
	stored := domain.RestoreProduct(domain.ProductStored{
		ID:        "id-1",
		Details:   domain.ProductDetails(inputFixture()),
		Active:    true,
		CreatedAt: baseTime,
		UpdatedAt: baseTime,
	})
	storeReturns := func(err error) func(f *fixture) {
		return func(f *fixture) { f.products.EXPECT().Create(gomock.Any(), stored).Return(err) }
	}
	tCases := []struct {
		name    string
		input   usecase.ProductInput
		mock    func(f *fixture)
		want    usecase.ProductView
		wantErr error
	}{
		{name: "a valid product is stored", input: inputFixture(), mock: storeReturns(nil), want: created},
		{
			name:    "a free product is refused and not stored",
			input:   inputWith(func(input *usecase.ProductInput) { input.Price = 0 }),
			mock:    func(*fixture) {},
			wantErr: domain.ErrInvalidPrice,
		},
		{
			name:    "a SKU in use is refused",
			input:   inputFixture(),
			mock:    storeReturns(domain.ErrSKUTaken),
			wantErr: domain.ErrSKUTaken,
		},
		{
			name:    "an unknown category is refused",
			input:   inputFixture(),
			mock:    storeReturns(domain.ErrUnknownCategory),
			wantErr: domain.ErrUnknownCategory,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.productUseCase.CreateProduct(t.Context(), tc.input)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("CreateProduct = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("CreateProduct = %+v, want %+v", got, tc.want)
			}
		})
	}
}
