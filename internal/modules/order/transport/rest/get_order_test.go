package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// GET /orders/{id} returns an order the caller may see, asking as staff for a caller with the role.
func TestHandlerGetOrder(t *testing.T) {
	returns := func(caller usecase.Caller, view usecase.OrderView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().GetOrder(gomock.Any(), caller, orderID).Return(view, err)
		}
	}
	paid := viewFixture()
	paid.State, paid.PaymentID = domain.StatePaid, "payment-1"
	paidJSON := strings.Replace(orderJSON, `"state":"cancelled"`, `"state":"paid","payment_id":"payment-1"`, 1)
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "a customer's order",
			target: "/v1/orders/" + orderID,
			mock:   returns(customer, viewFixture(), nil),
			want:   outcome{status: http.StatusOK, body: orderJSON},
		},
		{
			name:   "a paid order",
			target: "/v1/orders/" + orderID,
			mock:   returns(customer, paid, nil),
			want:   outcome{status: http.StatusOK, body: paidJSON},
		},
		{
			name:   "an order for staff",
			target: "/staff/orders/" + orderID,
			mock:   returns(staff, viewFixture(), nil),
			want:   outcome{status: http.StatusOK, body: orderJSON},
		},
		{
			name:   "an order the caller may not see",
			target: "/v1/orders/" + orderID,
			mock:   returns(customer, usecase.OrderView{}, domain.ErrOrderNotFound),
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "an ID that is not a UUID",
			target: "/v1/orders/latest",
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "a store failure",
			target: "/v1/orders/" + orderID,
			mock:   returns(customer, usecase.OrderView{}, errStoreDown),
			want:   outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"},
		},
		{
			name:   "no caller",
			target: "/open/orders/" + orderID,
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
	})
}
