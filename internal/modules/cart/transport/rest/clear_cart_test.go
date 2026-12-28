package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"
)

// DELETE /cart empties the caller's cart, and refuses a request with no caller.
func TestHandlerClearCart(t *testing.T) {
	clearing := func(err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().ClearCart(gomock.Any(), accountID).Return(err) }
	}
	checkExchanges(t, http.MethodDelete, []exchange{
		{name: "the cart is emptied", target: target, mock: clearing(nil), want: outcome{status: 204}},
		{
			name:   "a request with no caller is unauthenticated",
			target: "/v2/cart",
			want:   outcome{status: 401, code: "unauthenticated"},
		},
		{
			name:   "an unexpected error is an internal error that does not leak its cause",
			target: target,
			mock:   clearing(errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
