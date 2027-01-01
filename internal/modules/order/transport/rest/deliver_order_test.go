package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// POST /orders/{id}/deliver returns the delivered order, or 409 for one that is not on its way.
func TestHandlerDeliverOrder(t *testing.T) {
	const target = "/staff/orders/" + orderID + "/deliver"
	returns := func(view usecase.OrderView, err error) func(f *fixture) {
		return func(f *fixture) { f.useCases.EXPECT().DeliverOrder(gomock.Any(), orderID).Return(view, err) }
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "an order on its way",
			target: target,
			mock:   returns(shippedFixture(), nil),
			want:   outcome{status: http.StatusOK, body: shippedJSON},
		},
		{
			name:   "an order that was not shipped",
			target: target,
			mock:   returns(usecase.OrderView{}, domain.ErrInvalidTransition),
			want:   outcome{status: http.StatusConflict, code: "invalid_transition"},
		},
		{
			name:   "an unknown order",
			target: target,
			mock:   returns(usecase.OrderView{}, domain.ErrOrderNotFound),
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID",
			target: "/staff/orders/latest/deliver",
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
	})
}
