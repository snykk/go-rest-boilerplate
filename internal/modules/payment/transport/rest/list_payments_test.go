package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// GET /orders/{id}/payment answers 200 with every payment of the order, to its customer and to staff.
func TestHandlerListPayments(t *testing.T) {
	returns := func(caller usecase.Caller, views []usecase.PaymentView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().ListPayments(gomock.Any(), caller, orderID).Return(views, err)
		}
	}
	views := []usecase.PaymentView{processingView(), failedView()}
	refunded := processingView()
	refunded.State = domain.StateSucceeded
	refunded.Refund = &usecase.RefundView{ID: "refund-1", State: domain.RefundPending, Amount: 2250, CreatedAt: baseTime}
	refundedJSON := strings.Replace(strings.TrimSuffix(processingJSON, "}"), "processing", "succeeded", 1) +
		`,"refund":{"id":"refund-1","state":"pending","amount":2250,"created_at":"2026-12-28T09:00:00Z"}}`
	both := outcome{status: http.StatusOK, body: `{"items":[` + processingJSON + `,` + failedJSON + `]}`}
	checkExchanges(t, http.MethodGet, []exchange{
		{name: "to the customer", target: paymentTarget, mock: returns(customer, views, nil), want: both},
		{
			name:   "to staff",
			target: "/staff/orders/" + orderID + "/payment",
			mock:   returns(staff, views, nil),
			want:   both,
		},
		{
			name:   "a payment whose money goes back",
			target: paymentTarget,
			mock:   returns(customer, []usecase.PaymentView{refunded}, nil),
			want:   outcome{status: http.StatusOK, body: `{"items":[` + refundedJSON + `]}`},
		},
		{
			name:   "an order without payments",
			target: paymentTarget,
			mock:   returns(customer, nil, domain.ErrPaymentNotFound),
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "an order ID that is no UUID",
			target: "/v1/orders/first/payment",
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "a store failure",
			target: paymentTarget,
			mock:   returns(customer, nil, errStoreDown),
			want:   outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"},
		},
		{
			name:   "no caller",
			target: "/open/orders/" + orderID + "/payment",
			want:   outcome{status: http.StatusUnauthorized, code: "unauthenticated"},
		},
	})
}
