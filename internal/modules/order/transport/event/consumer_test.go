package event_test

import (
	"encoding/json"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Handle marks the order of a payment that succeeded as paid, and records on it one that failed and one whose money
// went back. An event of another type is done with, and a payload that is not JSON of the event's type is an error, as is a use case that fails.
func TestHandlerHandle(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	const payload = `{"event_id":"event-1","payment_id":"payment-1","order_id":"order-1","amount":2250,` +
		`"reason":"card_declined"}`
	want := usecase.PaymentEvent{ID: "event-1", OrderID: "order-1", PaymentID: "payment-1", Amount: 2250}
	paid := func(err error) func(useCases *MockUseCases) {
		return func(useCases *MockUseCases) {
			useCases.EXPECT().MarkPaid(gomock.Any(), want).Return(usecase.OrderView{}, err == nil, err)
		}
	}
	failed := func(useCases *MockUseCases) {
		unpaid := want
		unpaid.Amount = 0
		useCases.EXPECT().RecordPaymentFailure(gomock.Any(), unpaid, "card_declined").Return(nil)
	}
	refunded := func(useCases *MockUseCases) {
		useCases.EXPECT().RecordRefund(gomock.Any(), want).Return(nil)
	}
	tCases := []struct {
		name      string
		eventType string
		payload   string
		mock      func(useCases *MockUseCases)
		wantErr   bool
	}{
		{name: "a payment that succeeded", eventType: "payment.succeeded", payload: payload, mock: paid(nil)},
		{name: "a payment that failed", eventType: "payment.failed", payload: payload, mock: failed},
		{name: "a payment refunded", eventType: "payment.refund_succeeded", payload: payload, mock: refunded},
		{
			name:      "a use case that fails",
			eventType: "payment.succeeded",
			payload:   payload,
			mock:      paid(errStoreDown),
			wantErr:   true,
		},
		{name: "an event of another type", eventType: "payment.refund_failed", payload: payload},
		{name: "a succeeded payment that is none", eventType: "payment.succeeded", payload: `[]`, wantErr: true},
		{name: "a failed payment that is none", eventType: "payment.failed", payload: `"payment-1"`, wantErr: true},
		{name: "a refund that is none", eventType: "payment.refund_succeeded", payload: `[]`, wantErr: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			if tc.mock != nil {
				tc.mock(useCases)
			}

			err := event.NewHandler(useCases).Handle(t.Context(), stream.Record{Event: outbox.Event{
				ID:      "event-1",
				Type:    tc.eventType,
				Payload: json.RawMessage(tc.payload),
			}})

			if (err != nil) != tc.wantErr {
				t.Errorf("Handle = %v, want an error: %t", err, tc.wantErr)
			}
		})
	}
}
