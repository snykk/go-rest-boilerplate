package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

// PUT /products/{id}/stock records a count, 0 included, and refuses a missing or impossible one naming on_hand.
func TestHandlerSetStock(t *testing.T) {
	setting := func(onHand int, view usecase.StockView, err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().SetStock(gomock.Any(), productID, onHand).Return(view, err) }
	}
	refused := outcome{status: 422, code: "validation_failed", field: "on_hand"}
	checkExchanges(t, http.MethodPut, []exchange{
		{
			name:   "a count is recorded",
			target: target,
			body:   `{"on_hand":10}`,
			mock:   setting(10, viewFixture(), nil),
			want: outcome{
				status: 200,
				body:   `{"product_id":"` + productID + `","on_hand":10,"reserved":3,"available":7}`,
			},
		},
		{
			name:   "a count of none is recorded",
			target: target,
			body:   `{"on_hand":0}`,
			mock:   setting(0, usecase.StockView{ProductID: productID}, nil),
			want: outcome{
				status: 200,
				body:   `{"product_id":"` + productID + `","on_hand":0,"reserved":0,"available":0}`,
			},
		},
		{name: "a missing count is refused before the use case is called", target: target, body: `{}`, want: refused},
		{
			name:   "an impossible count is refused",
			target: target,
			body:   `{"on_hand":-1}`,
			mock:   setting(-1, usecase.StockView{}, domain.ErrInvalidOnHand),
			want:   refused,
		},
		{
			name:   "an unknown product is not found",
			target: target,
			body:   `{"on_hand":10}`,
			mock:   setting(10, usecase.StockView{}, domain.ErrProductNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/products/mug/stock",
			body:   `{"on_hand":10}`,
			want:   outcome{status: 404, code: "not_found"},
		},
	})
}
