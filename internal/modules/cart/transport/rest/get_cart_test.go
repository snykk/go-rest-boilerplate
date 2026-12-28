package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
)

// GET /cart returns the caller's cart, and refuses a request with no caller.
func TestHandlerGetCart(t *testing.T) {
	getting := func(view usecase.CartView, err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().GetCart(gomock.Any(), accountID).Return(view, err) }
	}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "the caller gets their cart",
			target: target,
			mock:   getting(viewFixture(), nil),
			want:   outcome{status: 200, body: cartJSON},
		},
		{
			name:   "an empty cart has an empty array and no currency",
			target: target,
			mock:   getting(usecase.CartView{}, nil),
			want:   outcome{status: 200, body: `{"items":[],"subtotal":0}`},
		},
		{
			name:   "a request with no caller is unauthenticated",
			target: "/v2/cart",
			want:   outcome{status: 401, code: "unauthenticated"},
		},
		{
			name:   "an unexpected error is an internal error that does not leak its cause",
			target: target,
			mock:   getting(usecase.CartView{}, errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
