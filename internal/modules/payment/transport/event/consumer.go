package event

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

//go:generate go tool mockgen -source=consumer.go -destination=consumer_mock_test.go -package=event_test

// group is the consumer group the module's replicas share, so each event is handled by one of them.
const group = "payment"

// UseCases is what the handlers need from the payment use cases. Handling an event again changes nothing.
type UseCases interface {
	// RefundPayment gives the money of a payment back at the provider, and reports whether this call did.
	RefundPayment(ctx context.Context, input usecase.RefundInput) (refunded bool, err error)
	// FailRefund gives the refund of a payment up for a reason, and reports whether this call did.
	FailRefund(ctx context.Context, input usecase.RefundInput, failureReason string) (failed bool, err error)
}

// Handler handles the events about orders over the module's use cases. It is safe for concurrent use when they are.
type Handler struct {
	useCases UseCases
}

// NewHandler returns a Handler over useCases.
func NewHandler(useCases UseCases) *Handler {
	return &Handler{useCases: useCases}
}

// NewConsumer returns the consumer that hands the events of the order module's stream to a Handler over useCases, and
// tells it of those it gives up.
func NewConsumer(
	client *goredis.Client, useCases UseCases, config stream.Config, log *slog.Logger,
	tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider,
) *stream.Consumer {
	handler := NewHandler(useCases)
	return stream.NewConsumer(client, contract.Stream, group, handler.Handle, config, log,
		tracerProvider, meterProvider, stream.WithDeadLetterHook(handler.GiveUp))
}

// Handle refunds the payment of an order that asks for it. It returns nil for an event of any other type, which does not
// concern the module, and an error for a payload that is not its type's and for a use case that fails, so the event is
// delivered again.
func (h *Handler) Handle(ctx context.Context, record stream.Record) error {
	if record.Event.Type != contract.TypeOrderRefundRequested {
		return nil
	}
	return h.refundRequested(ctx, record.Event)
}

// GiveUp fails the refund an order asked for with the event of record, which is not delivered again because of cause. It
// returns nil for an event of any other type and for a payload that is not its type's, which name no refund, and the use
// case's error when it fails.
func (h *Handler) GiveUp(ctx context.Context, record stream.Record, cause error) error {
	if record.Event.Type != contract.TypeOrderRefundRequested {
		return nil
	}
	return h.refundGivenUp(ctx, record.Event, cause)
}
