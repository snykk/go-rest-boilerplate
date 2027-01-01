package event

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

//go:generate go tool mockgen -source=consumer.go -destination=consumer_mock_test.go -package=event_test

// group is the consumer group the module's replicas share, so each event is handled by one of them.
const group = "order"

// UseCases is what the handlers need from the order use cases. Handling an event again changes nothing.
type UseCases interface {
	// MarkPaid makes the order of a payment that succeeded paid, and reports whether this event did.
	MarkPaid(ctx context.Context, event usecase.PaymentEvent) (order usecase.OrderView, paid bool, err error)
	// RecordPaymentFailure records on the order that a payment of it failed.
	RecordPaymentFailure(ctx context.Context, event usecase.PaymentEvent, reason string) error
	// RecordRefund records on the order that the money of its payment went back.
	RecordRefund(ctx context.Context, event usecase.PaymentEvent) error
}

// Handler handles the events about payments over the module's use cases. It is safe for concurrent use when they are.
type Handler struct {
	useCases UseCases
}

// NewHandler returns a Handler over useCases.
func NewHandler(useCases UseCases) *Handler {
	return &Handler{useCases: useCases}
}

// NewConsumer returns the consumer that hands the events of the payment module's stream to a Handler over useCases.
func NewConsumer(
	client *goredis.Client, useCases UseCases, config stream.Config, log *slog.Logger,
	tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider,
) *stream.Consumer {
	return stream.NewConsumer(client, contract.Stream, group, NewHandler(useCases).Handle, config, log,
		tracerProvider, meterProvider)
}

// Handle marks the order of a payment that succeeded as paid, and records on it one that failed and one whose money went
// back. It returns nil for an event of any other type, which does not concern the module, and an error for a payload
// that is not its type's and for a use case that fails, so the event is delivered again.
func (h *Handler) Handle(ctx context.Context, record stream.Record) error {
	switch record.Event.Type {
	case contract.TypePaymentSucceeded:
		return h.paymentSucceeded(ctx, record.Event)
	case contract.TypePaymentFailed:
		return h.paymentFailed(ctx, record.Event)
	case contract.TypeRefundSucceeded:
		return h.refundSucceeded(ctx, record.Event)
	default:
		return nil
	}
}
