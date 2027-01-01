package event_test

import (
	"encoding/json"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Handle emails the customer of an order that was paid, shipped, delivered or refunded, and that of a cancelled one
// with the reason in the module's own terms. An event of another type is done with, and a payload that is not JSON of
// the event's type is an error, as is a use case that fails.
func TestHandlerHandle(t *testing.T) {
	errMailDown := errors.New("dial tcp: connection refused")
	const paid = `{"event_id":"event-1","order_id":"order-1","account_id":"account-1",` +
		`"lines":[{"product_id":"mug","quantity":2,"unit_price":1250}],` +
		`"subtotal":2500,"discount":250,"total":2250,"currency":"USD"}`
	wantPaid := usecase.OrderPaid{
		ID:        "event-1",
		OrderID:   "order-1",
		AccountID: "account-1",
		Lines:     []usecase.OrderedLine{{ProductID: "mug", Quantity: 2, UnitPrice: 1250}},
		Subtotal:  2500,
		Discount:  250,
		Total:     2250,
		Currency:  "USD",
	}
	confirmed := func(err error) func(useCases *MockUseCases) {
		return func(useCases *MockUseCases) {
			useCases.EXPECT().SendOrderConfirmation(gomock.Any(), wantPaid).Return(err)
		}
	}
	cancelled := func(reason string) string {
		return `{"event_id":"event-1","order_id":"order-1","account_id":"account-1","reason":"` + reason + `"}`
	}
	told := func(reason domain.Reason) func(useCases *MockUseCases) {
		return func(useCases *MockUseCases) {
			useCases.EXPECT().SendOrderCancellation(gomock.Any(), usecase.OrderCancelled{
				ID:        "event-1",
				OrderID:   "order-1",
				AccountID: "account-1",
				Reason:    reason,
			}).Return(nil)
		}
	}
	shipped := func(useCases *MockUseCases) {
		useCases.EXPECT().SendOrderShipment(gomock.Any(), usecase.OrderShipped{
			ID:        "event-1",
			OrderID:   "order-1",
			AccountID: "account-1",
			Tracking:  "JNE 0042",
		}).Return(nil)
	}
	delivered := func(useCases *MockUseCases) {
		useCases.EXPECT().SendOrderDelivery(gomock.Any(), usecase.OrderDelivered{
			ID:         "event-1",
			OrderID:    "order-1",
			AccountID:  "account-1",
			ProductIDs: []string{"mug"},
		}).Return(nil)
	}
	refunded := func(useCases *MockUseCases) {
		useCases.EXPECT().SendOrderRefund(gomock.Any(), usecase.OrderRefunded{
			ID:        "event-1",
			OrderID:   "order-1",
			AccountID: "account-1",
			Amount:    2250,
			Currency:  "USD",
		}).Return(nil)
	}
	tCases := []struct {
		name      string
		eventType string
		payload   string
		mock      func(useCases *MockUseCases)
		wantErr   bool
	}{
		{name: "a paid order", eventType: "order.paid", payload: paid, mock: confirmed(nil)},
		{
			name:      "an expired order",
			eventType: "order.cancelled",
			payload:   cancelled("expired"),
			mock:      told(domain.ReasonNotPaid),
		},
		{
			name:      "an order its customer cancelled",
			eventType: "order.cancelled",
			payload:   cancelled("customer"),
			mock:      told(domain.ReasonCustomer),
		},
		{
			name:      "an order staff cancelled",
			eventType: "order.cancelled",
			payload:   cancelled("staff"),
			mock:      told(domain.ReasonStaff),
		},
		{
			name:      "an order cancelled for another reason",
			eventType: "order.cancelled",
			payload:   cancelled("fraud"),
			mock:      told(domain.ReasonUnknown),
		},
		{
			name:      "a shipped order",
			eventType: "order.shipped",
			payload:   `{"event_id":"event-1","order_id":"order-1","account_id":"account-1","tracking":"JNE 0042"}`,
			mock:      shipped,
		},
		{name: "a delivered order", eventType: "order.delivered", payload: paid, mock: delivered},
		{
			name:      "a refunded order",
			eventType: "order.refunded",
			payload:   `{"order_id":"order-1","account_id":"account-1","amount":2250,"currency":"USD"}`,
			mock:      refunded,
		},
		{
			name:      "a use case that fails",
			eventType: "order.paid",
			payload:   paid,
			mock:      confirmed(errMailDown),
			wantErr:   true,
		},
		{name: "an event of another type", eventType: "order.placed", payload: paid},
		{name: "a paid order that is none", eventType: "order.paid", payload: `[]`, wantErr: true},
		{name: "a cancelled order that is none", eventType: "order.cancelled", payload: `"order-1"`, wantErr: true},
		{name: "a shipped order that is none", eventType: "order.shipped", payload: `[]`, wantErr: true},
		{name: "a delivered order that is none", eventType: "order.delivered", payload: `[]`, wantErr: true},
		{name: "a refunded order that is none", eventType: "order.refunded", payload: `[]`, wantErr: true},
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
