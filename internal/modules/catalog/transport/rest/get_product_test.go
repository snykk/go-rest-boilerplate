package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// GET /products/{id} returns a product, and 404 for an ID of none and for one that is not a UUID.
func TestHandlerGetProduct(t *testing.T) {
	getting := func(view usecase.ProductView, err error) func(f *fixture) {
		return func(f *fixture) { f.products.EXPECT().Product(gomock.Any(), productID).Return(view, err) }
	}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "a product is returned",
			target: "/v1/products/" + productID,
			mock:   getting(viewFixture(), nil),
			want:   outcome{status: 200, body: productJSON},
		},
		{
			name:   "an unknown product is not found",
			target: "/v1/products/" + productID,
			mock:   getting(usecase.ProductView{}, domain.ErrProductNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/products/mug",
			want:   outcome{status: 404, code: "not_found"},
		},
	})
}
