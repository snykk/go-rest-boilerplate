package catalog_test

import (
	"errors"
	"maps"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// Active hands on what an order needs of each product the catalog sells, and the catalog's error.
func TestProductsActive(t *testing.T) {
	errDown := errors.New("catalog down")
	tCases := []struct {
		name    string
		found   map[string]contract.Product
		err     error
		want    map[string]usecase.Product
		wantErr error
	}{
		{
			name: "a product keeps its name and price",
			found: map[string]contract.Product{
				"product-1": {ID: "product-1", SKU: "MUG-01", Name: "Mug", Price: 1250, Currency: "USD"},
			},
			want: map[string]usecase.Product{"product-1": {Name: "Mug", Price: 1250, Currency: "USD"}},
		},
		{name: "a failure passes through", err: errDown, wantErr: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			productIDs := []string{"product-1", "product-2"}
			api.EXPECT().Products(gomock.Any(), productIDs).Return(tc.found, tc.err)

			got, err := catalog.NewProducts(api).Active(t.Context(), productIDs)

			if !maps.Equal(got, tc.want) || !errors.Is(err, tc.wantErr) {
				t.Errorf("Active = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
