package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// POST /orders/{id}/cancel returns the cancelled order, or 409 for one that is no longer pending.
func TestHandlerCancelOrder(t *testing.T) {
	returns := func(caller usecase.Caller, view usecase.OrderView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().CancelOrder(gomock.Any(), caller, orderID).Return(view, err)
		}
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "a customer's order",
			target: "/v1/orders/" + orderID + "/cancel",
			mock:   returns(customer, viewFixture(), nil),
			want:   outcome{status: http.StatusOK, body: orderJSON},
		},
		{
			name:   "an order cancelled by staff",
			target: "/staff/orders/" + orderID + "/cancel",
			mock:   returns(staff, viewFixture(), nil),
			want:   outcome{status: http.StatusOK, body: orderJSON},
		},
		{
			name:   "an order that is no longer pending",
			target: "/v1/orders/" + orderID + "/cancel",
			mock:   returns(customer, usecase.OrderView{}, domain.ErrInvalidTransition),
			want:   outcome{status: http.StatusConflict, code: "invalid_transition"},
		},
		{
			name:   "an unknown order",
			target: "/v1/orders/" + orderID + "/cancel",
			mock:   returns(customer, usecase.OrderView{}, domain.ErrOrderNotFound),
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID",
			target: "/v1/orders/latest/cancel",
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "no caller",
			target: "/open/orders/" + orderID + "/cancel",
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
	})
}
