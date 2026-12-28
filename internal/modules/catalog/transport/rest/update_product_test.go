package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// PUT /products/{id} replaces a product, and turns it on or off only when the body says so.
func TestHandlerUpdateProduct(t *testing.T) {
	const target = "/v1/products/" + productID
	on := true
	updating := func(active *bool, view usecase.ProductView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.products.EXPECT().UpdateProduct(gomock.Any(), productID, inputFixture(), active).Return(view, err)
		}
	}
	checkExchanges(t, http.MethodPut, []exchange{
		{
			name:   "a body with no active leaves it as it is",
			target: target,
			body:   productBody,
			mock:   updating(nil, viewFixture(), nil),
			want:   outcome{status: 200, body: productJSON},
		},
		{
			name:   "a body with active sets it",
			target: target,
			body:   strings.Replace(productBody, "{", `{"active":true,`, 1),
			mock:   updating(&on, viewFixture(), nil),
			want:   outcome{status: 200, body: productJSON},
		},
		{
			name:   "a missing price is refused before the use case is called",
			target: target,
			body:   strings.Replace(productBody, `,"price":1250`, "", 1),
			want:   outcome{status: 422, code: "validation_failed", field: "price"},
		},
		{
			name:   "an unknown product is not found",
			target: target,
			body:   productBody,
			mock:   updating(nil, usecase.ProductView{}, domain.ErrProductNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/products/mug",
			body:   productBody,
			want:   outcome{status: 404, code: "not_found"},
		},
	})
}
