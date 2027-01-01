package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// GET /orders returns a page of the orders the caller may see.
func TestHandlerListOrders(t *testing.T) {
	returns := func(caller usecase.Caller, input usecase.ListInput, page usecase.OrderPage, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().ListOrders(gomock.Any(), caller, input).Return(page, err)
		}
	}
	checkExchanges(t, http.MethodGet, []exchange{
		{
			name:   "a customer's orders",
			target: "/v1/orders",
			mock: returns(customer, usecase.ListInput{},
				usecase.OrderPage{Items: []usecase.OrderView{viewFixture()}, Total: 1, Limit: 20}, nil),
			want: outcome{status: http.StatusOK, body: `{"items":[` + orderJSON + `],"total":1,"limit":20,"offset":0}`},
		},
		{
			name:   "a page for staff that holds nothing",
			target: "/staff/orders?limit=5&offset=10",
			mock: returns(staff, usecase.ListInput{Limit: 5, Offset: 10},
				usecase.OrderPage{Total: 1, Limit: 5, Offset: 10}, nil),
			want: outcome{status: http.StatusOK, body: `{"items":[],"total":1,"limit":5,"offset":10}`},
		},
		{
			name:   "the orders staff have to ship",
			target: "/staff/orders?state=paid",
			mock:   returns(staff, usecase.ListInput{State: domain.StatePaid}, usecase.OrderPage{Limit: 20}, nil),
			want:   outcome{status: http.StatusOK, body: `{"items":[],"total":0,"limit":20,"offset":0}`},
		},
		{
			name:   "a state no order has",
			target: "/v1/orders?state=lost",
			want:   outcome{status: http.StatusBadRequest, code: "invalid_query"},
		},
		{
			name:   "a limit that is not a number",
			target: "/v1/orders?limit=all",
			want:   outcome{status: http.StatusBadRequest, code: "invalid_query"},
		},
		{
			name:   "a negative offset",
			target: "/v1/orders?offset=-1",
			want:   outcome{status: http.StatusBadRequest, code: "invalid_query"},
		},
		{
			name:   "a store failure",
			target: "/v1/orders",
			mock:   returns(customer, usecase.ListInput{}, usecase.OrderPage{}, errStoreDown),
			want:   outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"},
		},
		{
			name:   "no caller",
			target: "/open/orders",
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
	})
}
