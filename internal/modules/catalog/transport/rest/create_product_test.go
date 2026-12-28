package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

// POST /products stores a product. A refused part is 422 naming its field, and a SKU in use is a conflict.
func TestHandlerCreateProduct(t *testing.T) {
	creating := func(view usecase.ProductView, err error) func(f *fixture) {
		return func(f *fixture) { f.products.EXPECT().CreateProduct(gomock.Any(), inputFixture()).Return(view, err) }
	}
	failing := func(name string, err error, want outcome) exchange {
		return exchange{
			name:   name,
			target: "/v1/products",
			body:   productBody,
			mock:   creating(usecase.ProductView{}, err),
			want:   want,
		}
	}
	invalid := func(field string) outcome { return outcome{status: 422, code: "validation_failed", field: field} }
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "a product is created",
			target: "/v1/products",
			body:   productBody,
			mock:   creating(viewFixture(), nil),
			want:   outcome{status: 201, body: productJSON},
		},
		{
			name:   "a body that is not JSON is refused",
			target: "/v1/products",
			body:   "{",
			want:   outcome{status: 400, code: "malformed_json"},
		},
		{
			name:   "a missing name is refused before the use case is called",
			target: "/v1/products",
			body:   strings.Replace(productBody, `"name":"Mug",`, "", 1),
			want:   invalid("name"),
		},
		{
			name:   "a category that is not a UUID is refused before the use case is called",
			target: "/v1/products",
			body:   strings.Replace(productBody, categoryID, "mugs", 1),
			want:   invalid("category_id"),
		},
		failing("a refused SKU names its field", domain.ErrInvalidSKU, invalid("sku")),
		failing("a refused name names its field", domain.ErrInvalidName, invalid("name")),
		failing("a refused description names its field", domain.ErrInvalidDescription, invalid("description")),
		failing("a refused price names its field", domain.ErrInvalidPrice, invalid("price")),
		failing("an unknown category names its field", domain.ErrUnknownCategory, invalid("category_id")),
		failing("a SKU in use is a conflict", domain.ErrSKUTaken, outcome{status: 409, code: "sku_taken"}),
	})
}
