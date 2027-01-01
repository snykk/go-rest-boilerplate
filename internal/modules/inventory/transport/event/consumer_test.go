package event_test

import (
	"encoding/json"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Handle keeps the stock of a placed order, takes that of a paid one out of the store and gives back that of a
// cancelled or refunded one. An event of another type is done with, and a payload that is not JSON of the event's type
// is an error, as is a use case that fails.
func TestHandlerHandle(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	const payload = `{"event_id":"event-1","order_id":"order-1","account_id":"account-1"}`
	want := usecase.OrderEvent{ID: "event-1", OrderID: "order-1"}
	tCases := []struct {
		name      string
		eventType string
		payload   string
		mock      func(useCases *MockUseCases)
		wantErr   bool
	}{
		{
			name:      "a placed order",
			eventType: "order.placed",
			payload:   payload,
			mock:      func(useCases *MockUseCases) { useCases.EXPECT().MarkOrdered(gomock.Any(), want).Return(nil) },
		},
		{
			name:      "a paid order",
			eventType: "order.paid",
			payload:   payload,
			mock:      func(useCases *MockUseCases) { useCases.EXPECT().Commit(gomock.Any(), want).Return(true, nil) },
		},
		{
			name:      "a cancelled order",
			eventType: "order.cancelled",
			payload:   payload,
			mock:      func(useCases *MockUseCases) { useCases.EXPECT().Cancel(gomock.Any(), want).Return(nil) },
		},
		{
			name:      "a refunded order",
			eventType: "order.refunded",
			payload:   payload,
			mock:      func(useCases *MockUseCases) { useCases.EXPECT().Restock(gomock.Any(), want).Return(nil) },
		},
		{
			name:      "a use case that fails",
			eventType: "order.cancelled",
			payload:   payload,
			mock:      func(useCases *MockUseCases) { useCases.EXPECT().Cancel(gomock.Any(), want).Return(errStoreDown) },
			wantErr:   true,
		},
		{name: "an event of another type", eventType: "order.shipped", payload: payload},
		{name: "a placed order that is none", eventType: "order.placed", payload: `[]`, wantErr: true},
		{name: "a paid order that is none", eventType: "order.paid", payload: `1`, wantErr: true},
		{name: "a cancelled order that is none", eventType: "order.cancelled", payload: `"order-1"`, wantErr: true},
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
