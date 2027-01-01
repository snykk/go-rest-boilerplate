// Package event counts the orders that were paid and refunded in the sales report.
package event

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

//go:generate go tool mockgen -source=consumer.go -destination=consumer_mock_test.go -package=event_test

// group is the consumer group the module's replicas share, so each event is handled by one of them.
const group = "report"

// UseCases is what the handlers need from the report use cases. Handling an event again changes nothing.
type UseCases interface {
	// RecordSale adds an order that was paid to the report.
	RecordSale(ctx context.Context, sale usecase.Entry) error
	// RecordRefund adds what went back to a customer to the report.
	RecordRefund(ctx context.Context, refund usecase.Entry) error
}

// Handler handles the events about orders over the module's use cases. It is safe for concurrent use when they are.
type Handler struct {
	useCases UseCases
}

// NewHandler returns a Handler over useCases.
func NewHandler(useCases UseCases) *Handler {
	return &Handler{useCases: useCases}
}

// NewConsumer returns the consumer that hands the events of contract.Stream to a Handler over useCases. The first time
// it runs it starts with the oldest event the stream still holds.
func NewConsumer(
	client *goredis.Client, useCases UseCases, config stream.Config, log *slog.Logger,
	tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider,
) *stream.Consumer {
	return stream.NewConsumer(client, contract.Stream, group, NewHandler(useCases).Handle, config, log,
		tracerProvider, meterProvider)
}

// Handle adds a paid and a refunded order to the report. It returns nil for an event of any other type, which does not
// concern the module, and an error for a payload that is not its type's and for a use case that fails, so the event is
// delivered again.
func (h *Handler) Handle(ctx context.Context, record stream.Record) error {
	switch record.Event.Type {
	case contract.TypeOrderPaid:
		return h.orderPaid(ctx, record.Event)
	case contract.TypeOrderRefunded:
		return h.orderRefunded(ctx, record.Event)
	default:
		return nil
	}
}
