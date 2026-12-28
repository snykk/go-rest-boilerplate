package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// GET /products passes every parameter of the query on and returns the page. A parameter it cannot use is refused with
// invalid_query before the use cases are called.
func TestHandlerListProducts(t *testing.T) {
	listing := func(query usecase.ProductQuery, page usecase.ProductPage, err error) func(f *fixture) {
		return func(f *fixture) { f.products.EXPECT().ListProducts(gomock.Any(), query).Return(page, err) }
	}
	refused := outcome{status: 400, code: "invalid_query"}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name: "every parameter reaches the use case",
			target: "/v1/products?category=" + categoryID +
				"&min_price=100&max_price=2000&q=mug&sort=price&limit=5&offset=10",
			mock: listing(usecase.ProductQuery{
				CategoryID: categoryID,
				MinPrice:   100,
				MaxPrice:   2000,
				Text:       "mug",
				Sort:       usecase.SortPrice,
				Limit:      5,
				Offset:     10,
			}, usecase.ProductPage{
				Items:  []usecase.ProductView{viewFixture()},
				Total:  11,
				Limit:  5,
				Offset: 10,
			}, nil),
			want: outcome{status: 200, body: `{"items":[` + productJSON + `],"total":11,"limit":5,"offset":10}`},
		},
		{
			name:   "an empty page is an empty array, not null",
			target: "/v1/products",
			mock:   listing(usecase.ProductQuery{}, usecase.ProductPage{Limit: 20}, nil),
			want:   outcome{status: 200, body: `{"items":[],"total":0,"limit":20,"offset":0}`},
		},
		{name: "a category that is not a UUID is refused", target: "/v1/products?category=mugs", want: refused},
		{name: "a price that is not a number is refused", target: "/v1/products?min_price=cheap", want: refused},
		{name: "a negative price is refused", target: "/v1/products?max_price=-1", want: refused},
		{name: "an unknown sort is refused", target: "/v1/products?sort=random", want: refused},
		{name: "a negative limit is refused", target: "/v1/products?limit=-1", want: refused},
		{name: "an offset that is not a number is refused", target: "/v1/products?offset=x", want: refused},
		{name: "a search of 101 characters is refused", target: "/v1/products?q=" + strings.Repeat("a", 101), want: refused},
		{
			name:   "an unexpected error is an internal error that does not leak its cause",
			target: "/v1/products",
			mock:   listing(usecase.ProductQuery{}, usecase.ProductPage{}, errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
