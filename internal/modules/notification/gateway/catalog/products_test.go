package catalog_test

import (
	"errors"
	"maps"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/catalog"
)

// Names returns the names of the products the catalog knows, by their ID, and passes its failure through.
func TestProductsNames(t *testing.T) {
	errDown := errors.New("catalog down")
	tCases := []struct {
		name  string
		found map[string]contract.Product
		err   error
		want  map[string]string
	}{
		{
			name:  "one of the products is sold",
			found: map[string]contract.Product{"mug": {ID: "mug", Name: "Mug", Price: 1250, Currency: "USD"}},
			want:  map[string]string{"mug": "Mug"},
		},
		{name: "a failure passes through", err: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().Products(gomock.Any(), []string{"mug", "bowl"}).Return(tc.found, tc.err)

			got, err := catalog.NewProducts(api).Names(t.Context(), []string{"mug", "bowl"})

			if !maps.Equal(got, tc.want) || !errors.Is(err, tc.err) {
				t.Errorf("Names = %v, %v, want %v, %v", got, err, tc.want, tc.err)
			}
		})
	}
}
