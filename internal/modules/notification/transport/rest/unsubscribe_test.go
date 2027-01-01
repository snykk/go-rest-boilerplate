package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"
)

// DELETE /products/{id}/stock-alert removes the caller's alert for the product.
func TestHandlerUnsubscribe(t *testing.T) {
	unsubscribing := func(err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().Unsubscribe(gomock.Any(), accountID, productID).Return(err) }
	}
	checkExchanges(t, http.MethodDelete, []exchange{
		{name: "the alert is removed", target: path, mock: unsubscribing(nil), want: outcome{status: 204}},
		{
			name:   "an ID that is no UUID is not found",
			target: "/v1/products/mug/stock-alert",
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "a request with no caller is unauthenticated",
			target: "/v2/products/" + productID + "/stock-alert",
			want:   outcome{status: 401, code: "unauthenticated"},
		},
		{
			name:   "an unexpected error is an internal error that does not leak its cause",
			target: path,
			mock:   unsubscribing(errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
