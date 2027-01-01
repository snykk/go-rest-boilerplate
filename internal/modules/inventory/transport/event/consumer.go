// Package event applies what happens to orders to the stock reserved for them.
package event

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

//go:generate go tool mockgen -source=consumer.go -destination=consumer_mock_test.go -package=event_test

// group is the consumer group the module's replicas share, so each event is handled by one of them.
const group = "inventory"

// UseCases is what the handlers need from the reservation use cases. Handling an event again changes nothing.
type UseCases interface {
	// MarkOrdered keeps the reservation of a placed order until the order is paid or cancelled.
	MarkOrdered(ctx context.Context, event usecase.OrderEvent) error
	// Commit takes the units of a paid order out of the store, and reports whether they had been released before.
	Commit(ctx context.Context, event usecase.OrderEvent) (oversold bool, err error)
	// Cancel gives back the units of a cancelled order.
	Cancel(ctx context.Context, event usecase.OrderEvent) error
	// Restock gives back the units of a refunded order, or fails until its payment was seen.
	Restock(ctx context.Context, event usecase.OrderEvent) error
}

// Handler handles the events about orders over the module's use cases. It is safe for concurrent use when they are.
type Handler struct {
	useCases UseCases
}

// NewHandler returns a Handler over useCases.
func NewHandler(useCases UseCases) *Handler {
	return &Handler{useCases: useCases}
}

// NewConsumer returns the consumer that hands the events of contract.Stream to a Handler over useCases.
func NewConsumer(
	client *goredis.Client, useCases UseCases, config stream.Config, log *slog.Logger,
	tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider,
) *stream.Consumer {
	return stream.NewConsumer(client, contract.Stream, group, NewHandler(useCases).Handle, config, log,
		tracerProvider, meterProvider)
}

// Handle keeps the stock of a placed order, takes that of a paid one out of the store and gives back that of a
// cancelled or refunded one. It returns nil for an event of any other type, which does not concern the module, and an
// error for a payload that is not its type's and for a use case that fails, so the event is delivered again.
func (h *Handler) Handle(ctx context.Context, record stream.Record) error {
	switch record.Event.Type {
	case contract.TypeOrderPlaced:
		return h.orderPlaced(ctx, record.Event)
	case contract.TypeOrderPaid:
		return h.orderPaid(ctx, record.Event)
	case contract.TypeOrderCancelled:
		return h.orderCancelled(ctx, record.Event)
	case contract.TypeOrderRefunded:
		return h.orderRefunded(ctx, record.Event)
	default:
		return nil
	}
}
