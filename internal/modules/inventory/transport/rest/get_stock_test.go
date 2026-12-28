package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

// GET /products/{id}/stock tells how many units can be ordered, never how many are on hand or reserved.
func TestHandlerGetStock(t *testing.T) {
	getting := func(view usecase.StockView, err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().Stock(gomock.Any(), productID).Return(view, err) }
	}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "a product in stock",
			target: target,
			mock:   getting(viewFixture(), nil),
			want:   outcome{status: 200, body: `{"product_id":"` + productID + `","available":7,"in_stock":true}`},
		},
		{
			name:   "a product out of stock",
			target: target,
			mock:   getting(usecase.StockView{ProductID: productID, OnHand: 3, Reserved: 3}, nil),
			want:   outcome{status: 200, body: `{"product_id":"` + productID + `","available":0,"in_stock":false}`},
		},
		{
			name:   "an unknown product is not found",
			target: target,
			mock:   getting(usecase.StockView{}, domain.ErrProductNotFound),
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID is not found",
			target: "/v1/products/mug/stock",
			want:   outcome{status: 404, code: "not_found"},
		},
		{
			name:   "an unexpected error is an internal error that does not leak its cause",
			target: target,
			mock:   getting(usecase.StockView{}, errStoreDown),
			want:   outcome{status: 500, code: "internal", logged: "10.0.0.1"},
		},
	})
}
