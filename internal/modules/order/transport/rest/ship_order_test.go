package rest_test

import (
	"net/http"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// shippedFixture is viewFixture on its way to the customer, and shippedJSON the same as a response.
func shippedFixture() usecase.OrderView {
	view := viewFixture()
	view.State, view.Tracking = domain.StateShipped, "JNE 0042"
	view.History = []domain.HistoryEntry{{State: domain.StateShipped, At: baseTime}}
	return view
}

const shippedJSON = `{"id":"` + orderID + `","account_id":"` + accountID + `","state":"shipped","lines":` + linesJSON +
	`,"currency":"USD","subtotal":2500,"voucher_code":"WELCOME10","discount":250,"total":2250,"address":` +
	`{"recipient":"Ada Lovelace","phone":"+44 20 7946 0000","street":"12 St James's Square","city":"London",` +
	`"postal_code":"SW1Y 4JH","note":"Ring twice"},"tracking":"JNE 0042","placed_at":"2026-12-28T09:00:00Z",` +
	`"expires_at":"2026-12-28T09:15:00Z","history":[{"state":"shipped","note":"","at":"2026-12-28T09:00:00Z"}]}`

// POST /orders/{id}/ship returns the shipped order with its tracking, or 409 for one that is not paid.
func TestHandlerShipOrder(t *testing.T) {
	const target, body = "/staff/orders/" + orderID + "/ship", `{"tracking":"JNE 0042"}`
	returns := func(view usecase.OrderView, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().ShipOrder(gomock.Any(), orderID, "JNE 0042").Return(view, err)
		}
	}
	checkExchanges(t, http.MethodPost, []exchange{
		{
			name:   "a paid order",
			target: target,
			body:   body,
			mock:   returns(shippedFixture(), nil),
			want:   outcome{status: http.StatusOK, body: shippedJSON},
		},
		{
			name:   "an order that is not paid",
			target: target,
			body:   body,
			mock:   returns(usecase.OrderView{}, domain.ErrInvalidTransition),
			want:   outcome{status: http.StatusConflict, code: "invalid_transition"},
		},
		{
			name:   "an unknown order",
			target: target,
			body:   body,
			mock:   returns(usecase.OrderView{}, domain.ErrOrderNotFound),
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
		{
			name:   "a tracking the order refuses",
			target: target,
			body:   body,
			mock:   returns(usecase.OrderView{}, domain.ErrInvalidTracking),
			want:   outcome{status: http.StatusUnprocessableEntity, code: "validation_failed", field: "tracking"},
		},
		{
			name:   "no tracking",
			target: target,
			body:   `{}`,
			want:   outcome{status: http.StatusUnprocessableEntity, code: "validation_failed", field: "tracking"},
		},
		{
			name:   "a body that is not JSON",
			target: target,
			body:   `tracking`,
			want:   outcome{status: http.StatusBadRequest, code: "malformed_json"},
		},
		{
			name:   "an ID that is not a UUID",
			target: "/staff/orders/latest/ship",
			body:   body,
			want:   outcome{status: http.StatusNotFound, code: "not_found"},
		},
	})
}
