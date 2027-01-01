package event_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Handle makes the alerts of a product that became available due. An event of another type is done with, and a payload
// that is not JSON of the event's type is an error, as is a use case that fails.
func TestStockHandlerHandle(t *testing.T) {
	const available = `{"event_id":"event-1","product_id":"mug","at":"2027-01-01T09:00:00Z","available":5}`
	due := func(err error) func(useCases *MockStockUseCases) {
		return func(useCases *MockStockUseCases) {
			useCases.EXPECT().MarkAlertsDue(gomock.Any(), usecase.StockAvailable{
				ProductID: "mug",
				At:        time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC),
			}).Return(err)
		}
	}
	tCases := []struct {
		name      string
		eventType string
		payload   string
		mock      func(useCases *MockStockUseCases)
		wantErr   bool
	}{
		{name: "a product that is available", eventType: "stock.available", payload: available, mock: due(nil)},
		{
			name:      "a use case that fails",
			eventType: "stock.available",
			payload:   available,
			mock:      due(errors.New("dial tcp: connection refused")),
			wantErr:   true,
		},
		{name: "an event of another type", eventType: "stock.counted", payload: available},
		{name: "a product that is none", eventType: "stock.available", payload: `[]`, wantErr: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockStockUseCases(gomock.NewController(t))
			if tc.mock != nil {
				tc.mock(useCases)
			}

			err := event.NewStockHandler(useCases).Handle(t.Context(), stream.Record{Event: outbox.Event{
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
