package event_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

const requested = `{"event_id":"event-1","order_id":"order-1","payment_id":"payment-1","amount":2250,"currency":"USD",` +
	`"reason":"order_cancelled"}`

var (
	errStoreDown = errors.New("dial tcp: connection refused")
	input        = usecase.RefundInput{PaymentID: "payment-1", Amount: 2250, Reason: "order_cancelled"}
)

func recordOf(eventType, payload string) stream.Record {
	return stream.Record{Event: outbox.Event{ID: "event-1", Type: eventType, Payload: json.RawMessage(payload)}}
}

// Handle refunds the payment an order asks the money back of. An event of another type is done with, and a payload that
// is not the event's is an error, as is a refund that fails.
func TestHandlerHandle(t *testing.T) {
	refund := func(err error) func(useCases *MockUseCases) {
		return func(useCases *MockUseCases) {
			useCases.EXPECT().RefundPayment(gomock.Any(), input).Return(err == nil, err)
		}
	}
	tCases := []struct {
		name      string
		eventType string
		payload   string
		mock      func(useCases *MockUseCases)
		wantErr   bool
	}{
		{name: "a refund", eventType: "order.refund_requested", payload: requested, mock: refund(nil)},
		{
			name:      "a refund that fails",
			eventType: "order.refund_requested",
			payload:   requested,
			mock:      refund(domain.ErrProviderUnavailable),
			wantErr:   true,
		},
		{name: "a refund that is none", eventType: "order.refund_requested", payload: `[]`, wantErr: true},
		{name: "an event of another type", eventType: "order.paid", payload: requested},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			if tc.mock != nil {
				tc.mock(useCases)
			}

			err := event.NewHandler(useCases).Handle(t.Context(), recordOf(tc.eventType, tc.payload))

			if (err != nil) != tc.wantErr {
				t.Errorf("Handle = %v, want an error: %t", err, tc.wantErr)
			}
		})
	}
}

// GiveUp fails the refund of an event that is not delivered again, for the reason its last failure gives, and has
// nothing to do for any other event.
func TestHandlerGiveUp(t *testing.T) {
	fail := func(reason string, err error) func(useCases *MockUseCases) {
		return func(useCases *MockUseCases) {
			useCases.EXPECT().FailRefund(gomock.Any(), input, reason).Return(err == nil, err)
		}
	}
	unavailable := fmt.Errorf("%w: it answered 503", domain.ErrProviderUnavailable)
	tCases := []struct {
		name      string
		eventType string
		payload   string
		cause     error
		mock      func(useCases *MockUseCases)
		wantErr   error
	}{
		{name: "the provider is down", cause: unavailable, mock: fail("provider_unavailable", nil)},
		{name: "the provider refuses", cause: domain.ErrRefundRefused, mock: fail("refused", nil)},
		{name: "the payment was not paid", cause: domain.ErrNotRefundable, mock: fail("refused", nil)},
		{name: "anything else", cause: errStoreDown, mock: fail("error", nil)},
		{name: "a store failure", cause: unavailable, mock: fail("provider_unavailable", errStoreDown), wantErr: errStoreDown},
		{name: "a refund that is none", payload: `[]`, cause: errStoreDown},
		{name: "an event of another type", eventType: "order.paid", cause: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMockUseCases(gomock.NewController(t))
			if tc.mock != nil {
				tc.mock(useCases)
			}
			eventType, payload := "order.refund_requested", requested
			if tc.eventType != "" {
				eventType = tc.eventType
			}
			if tc.payload != "" {
				payload = tc.payload
			}

			err := event.NewHandler(useCases).GiveUp(t.Context(), recordOf(eventType, payload), tc.cause)

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("GiveUp = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
