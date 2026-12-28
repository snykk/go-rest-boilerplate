package event_test

import (
	"encoding/json"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Handle takes the units of a placed order out of the cart. An event of another type is done with, and a payload that
// is not a placed order is an error, as is a use case that fails.
func TestHandlerHandle(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	const payload = `{"event_id":"event-1","order_id":"order-1","account_id":"account-1",` +
		`"lines":[{"product_id":"mug","quantity":2,"unit_price":1250}]}`
	want := usecase.OrderPlaced{
		ID:        "event-1",
		AccountID: "account-1",
		Items:     []contract.Item{{ProductID: "mug", Quantity: 2}},
	}
	tCases := []struct {
		name      string
		eventType string
		payload   string
		handled   bool // the use case is called
		failure   error
		wantErr   bool
	}{
		{name: "a placed order", eventType: "order.placed", payload: payload, handled: true},
		{
			name:      "a use case that fails",
			eventType: "order.placed",
			payload:   payload,
			handled:   true,
			failure:   errStoreDown,
			wantErr:   true,
		},
		{name: "an event of another type", eventType: "order.cancelled", payload: payload},
		{name: "a placed order that is none", eventType: "order.placed", payload: `[]`, wantErr: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			if tc.handled {
				useCases.EXPECT().RemoveOrdered(gomock.Any(), want).Return(tc.failure)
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
