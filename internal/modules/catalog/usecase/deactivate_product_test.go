package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// DeactivateProduct takes a product out of the catalog and keeps everything else of it; doing it again changes
// nothing. An unknown product is not found.
func TestDeactivateProduct(t *testing.T) {
	deactivated := storedProduct(productID, false).Stored()
	deactivated.UpdatedAt = baseTime
	tCases := []struct {
		name    string
		stored  *domain.Product
		want    domain.ProductStored
		wantErr error
	}{
		{name: "an active product is deactivated now", stored: storedProduct(productID, true), want: deactivated},
		{
			name:   "a deactivated product stays as it is",
			stored: storedProduct(productID, false),
			want:   storedProduct(productID, false).Stored(),
		},
		{name: "an unknown product is not found", wantErr: domain.ErrProductNotFound},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.stored != nil {
				f.expectUpdate(tc.stored)
			} else {
				f.products.EXPECT().Update(gomock.Any(), productID, gomock.Any()).Return(nil, tc.wantErr)
			}

			err := f.productUseCase.DeactivateProduct(t.Context(), productID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("DeactivateProduct = %v, want %v", err, tc.wantErr)
			}
			if tc.stored != nil && tc.stored.Stored() != tc.want {
				t.Errorf("DeactivateProduct left %+v, want %+v", tc.stored.Stored(), tc.want)
			}
		})
	}
}
