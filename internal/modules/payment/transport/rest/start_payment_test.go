package rest_test

import (
	"errors"
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

const paymentTarget = "/v1/orders/" + orderID + "/payment"

// startReturns expects the account to pay its order.
func startReturns(view usecase.PaymentView, err error) func(f *fixture) {
	return func(f *fixture) {
		f.useCases.EXPECT().StartPayment(gomock.Any(), accountID, orderID).Return(view, err)
	}
}

// POST /orders/{id}/payment answers 201 with the payment to confirm, or the problem of what stands in its way.
func TestHandlerStartPayment(t *testing.T) {
	refused := func(name string, err error, want outcome) exchange {
		return exchange{name: name, target: paymentTarget, mock: startReturns(usecase.PaymentView{}, err), want: want}
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "a payment to confirm",
			target: paymentTarget,
			mock:   startReturns(processingView(), nil),
			want:   outcome{status: http.StatusCreated, body: processingJSON},
		},
		{
			name:   "an order ID that is no UUID",
			target: "/v1/orders/first/payment",
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		refused("an order of someone else", domain.ErrOrderNotFound,
			outcome{status: http.StatusNotFound, code: "not_found"}),
		refused("an order that cannot be paid", domain.ErrOrderNotPayable,
			outcome{status: http.StatusConflict, code: "order_not_payable"}),
		refused("a provider that cannot be reached", errors.Join(domain.ErrProviderUnavailable, errStoreDown),
			outcome{status: http.StatusServiceUnavailable, code: "payment_provider_unavailable", logged: "10.0.0.1"}),
		refused("a store failure", errStoreDown,
			outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"}),
		{
			name:   "no caller",
			target: "/open/orders/" + orderID + "/payment",
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
	})
}
