package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
)

// PUT /cart/items/{product_id} sets a quantity, 0 included, and returns the cart. A missing or impossible quantity is
// 422, a product not sold 404 and a full cart 409.
func TestHandlerSetItem(t *testing.T) {
	setting := func(quantity int, view usecase.CartView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().SetItem(gomock.Any(), accountID, productID, quantity).Return(view, err)
		}
	}
	refused := outcome{status: 422, code: "validation_failed", field: "quantity"}
	checkExchanges(t, http.MethodPut, []exchange{
		{
			name:   "a quantity is set",
			target: itemTarget,
			body:   `{"quantity":2}`,
			mock:   setting(2, viewFixture(), nil),
			want:   outcome{status: 200, body: cartJSON},
		},
		{
			name:   "0 is passed on",
			target: itemTarget,
			body:   `{"quantity":0}`,
			mock:   setting(0, usecase.CartView{}, nil),
			want:   outcome{status: 200, body: `{"items":[],"subtotal":0}`},
		},
		{name: "a missing quantity is refused before the use case is called", target: itemTarget, body: `{}`, want: refused},
		{
			name:   "an impossible quantity is refused",
			target: itemTarget,
			body:   `{"quantity":100}`,
			mock:   setting(100, usecase.CartView{}, domain.ErrInvalidQuantity),
			want:   refused,
		},
		{
			name:   "a product not sold is not found",
			target: itemTarget,
			body:   `{"quantity":2}`,
			mock:   setting(2, usecase.CartView{}, domain.ErrProductNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/cart/items/mug",
			body:   `{"quantity":2}`,
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "a full cart is a conflict",
			target: itemTarget,
			body:   `{"quantity":2}`,
			mock:   setting(2, usecase.CartView{}, domain.ErrCartFull),
			want:   outcome{status: 409, code: "cart_full"},
		},
		{
			name:   "a request with no caller is unauthenticated",
			target: "/v2/cart/items/" + productID,
			body:   `{"quantity":2}`,
			want:   outcome{status: 401, code: "unauthenticated"},
		},
	})
}
