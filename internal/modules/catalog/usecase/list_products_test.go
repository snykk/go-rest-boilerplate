package usecase_test

import (
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// ListProducts passes the filters on, fills in the sort and the page size a query leaves out, keeps the page within
// its bounds, and passes the store's error on.
func TestListProducts(t *testing.T) {
	filtered := usecase.ProductQuery{
		CategoryID: categoryID,
		MinPrice:   100,
		MaxPrice:   2000,
		Text:       "mug",
		Sort:       usecase.SortPrice,
		Limit:      5,
		Offset:     10,
	}
	tCases := []struct {
		name      string
		query     usecase.ProductQuery
		wantQuery usecase.ProductQuery
		storeErr  error
	}{
		{name: "every filter reaches the store", query: filtered, wantQuery: filtered},
		{
			name:      "a query that asks for nothing gets the newest 20",
			wantQuery: usecase.ProductQuery{Sort: usecase.SortNewest, Limit: 20},
		},
		{
			name:      "a page past the bounds is brought within them",
			query:     usecase.ProductQuery{Sort: usecase.SortName, Limit: 1000, Offset: -5},
			wantQuery: usecase.ProductQuery{Sort: usecase.SortName, Limit: 100},
		},
		{
			name:      "a store failure passes through",
			wantQuery: usecase.ProductQuery{Sort: usecase.SortNewest, Limit: 20},
			storeErr:  errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.products.EXPECT().List(gomock.Any(), tc.wantQuery).
				Return([]domain.Product{*storedProduct(productID, true)}, 31, tc.storeErr)

			got, err := f.productUseCase.ListProducts(t.Context(), tc.query)

			if !errors.Is(err, tc.storeErr) {
				t.Fatalf("ListProducts = %v, want %v", err, tc.storeErr)
			}
			want := usecase.ProductPage{
				Items:  []usecase.ProductView{viewFixture()},
				Total:  31,
				Limit:  tc.wantQuery.Limit,
				Offset: tc.wantQuery.Offset,
			}
			if tc.storeErr != nil {
				want = usecase.ProductPage{}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ListProducts = %+v, want %+v", got, want)
			}
		})
	}
}
