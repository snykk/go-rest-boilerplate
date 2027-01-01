package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// POST /products/{id}/stock-alert sets an alert of the caller for a product the store sells.
func TestHandlerSubscribe(t *testing.T) {
	subscribing := func(err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().Subscribe(gomock.Any(), accountID, productID).Return(err) }
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{name: "an alert is set", target: path, mock: subscribing(nil), want: outcome{status: 204}},
		{
			name:   "a product the store does not sell is not found",
			target: path,
			mock:   subscribing(domain.ErrProductNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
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
			mock:   subscribing(errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
