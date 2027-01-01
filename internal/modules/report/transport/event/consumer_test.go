package event_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Handle counts a paid order with its total and a refunded one with what went back. An event of another type is done
// with, and a payload that is not JSON of the event's type is an error, as is a use case that fails.
func TestHandlerHandle(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	const (
		paid = `{"order_id":"order-1","at":"2026-12-28T09:00:00Z","subtotal":2500,"discount":250,"total":2250,` +
			`"currency":"USD"}`
		refunded = `{"order_id":"order-1","at":"2026-12-28T09:00:00Z","amount":2250,"currency":"USD"}`
	)
	want := usecase.Entry{
		EventID:  "event-1",
		At:       time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC),
		Amount:   2250,
		Currency: "USD",
	}
	tCases := []struct {
		name      string
		eventType string
		payload   string
		mock      func(useCases *MockUseCases)
		wantErr   bool
	}{
		{
			name:      "a paid order",
			eventType: "order.paid",
			payload:   paid,
			mock:      func(useCases *MockUseCases) { useCases.EXPECT().RecordSale(gomock.Any(), want).Return(nil) },
		},
		{
			name:      "a refunded order",
			eventType: "order.refunded",
			payload:   refunded,
			mock:      func(useCases *MockUseCases) { useCases.EXPECT().RecordRefund(gomock.Any(), want).Return(nil) },
		},
		{
			name:      "a use case that fails",
			eventType: "order.paid",
			payload:   paid,
			mock: func(useCases *MockUseCases) {
				useCases.EXPECT().RecordSale(gomock.Any(), want).Return(errStoreDown)
			},
			wantErr: true,
		},
		{name: "an event of another type", eventType: "order.cancelled", payload: paid},
		{name: "a paid order that is none", eventType: "order.paid", payload: `[]`, wantErr: true},
		{name: "a refunded order that is none", eventType: "order.refunded", payload: `"order-1"`, wantErr: true},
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
