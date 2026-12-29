package catalog_test

import (
	"errors"
	"maps"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

const productID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// Products returns the active products by ID as contract.Product, leaving out an ID of none, and passes a store
// failure on.
func TestAPIProducts(t *testing.T) {
	tCases := []struct {
		name     string
		views    []usecase.ProductView
		storeErr error
		want     map[string]contract.Product
	}{
		{
			name: "an active product is returned under its ID",
			views: []usecase.ProductView{{
				ID:          productID,
				SKU:         "MUG-01",
				Name:        "Mug",
				Description: "Holds tea.",
				Price:       1250,
				Currency:    "USD",
				Active:      true,
			}},
			want: map[string]contract.Product{productID: {
				ID:       productID,
				SKU:      "MUG-01",
				Name:     "Mug",
				Price:    1250,
				Currency: "USD",
			}},
		},
		{name: "no active product gives an empty map", want: map[string]contract.Product{}},
		{name: "a store failure passes through", storeErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := NewMockProductReader(gomock.NewController(t))
			ids := []string{productID, "another"}
			reader.EXPECT().ActiveProducts(gomock.Any(), ids).Return(tc.views, tc.storeErr)

			got, err := catalog.NewAPI(reader).Products(t.Context(), ids)

			if !errors.Is(err, tc.storeErr) {
				t.Fatalf("Products = %v, want %v", err, tc.storeErr)
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("Products = %+v, want %+v", got, tc.want)
			}
		})
	}
}
