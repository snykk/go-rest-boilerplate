package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// DELETE /products/{id} deactivates a product, and answers 404 for an ID of none.
func TestHandlerDeleteProduct(t *testing.T) {
	deactivating := func(err error) func(f *fixture) {
		return func(f *fixture) { f.products.EXPECT().DeactivateProduct(gomock.Any(), productID).Return(err) }
	}
	checkExchanges(t, http.MethodDelete, []exchange{
		{
			name:   "a product is deactivated",
			target: "/v1/products/" + productID,
			mock:   deactivating(nil),
			want:   outcome{status: 204},
		},
		{
			name:   "an unknown product is not found",
			target: "/v1/products/" + productID,
			mock:   deactivating(domain.ErrProductNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/products/mug",
			want:   outcome{status: 404, code: "not_found"},
		},
	})
}
