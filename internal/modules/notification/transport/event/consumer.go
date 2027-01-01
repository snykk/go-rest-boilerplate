// Package event emails customers about what happens to their orders, and hands the stock that is available again to
// those who wait for it.
package event

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

//go:generate go tool mockgen -source=consumer.go -destination=consumer_mock_test.go -package=event_test

// group is the consumer group the module's replicas share on each stream, so each event is handled by one of them.
const group = "notification"

// UseCases is what the handlers need from the notification use cases. An event whose email was sent sends no other.
type UseCases interface {
	// SendOrderConfirmation emails the customer of an order they paid.
	SendOrderConfirmation(ctx context.Context, event usecase.OrderPaid) error
	// SendOrderCancellation emails the customer of an order that was cancelled.
	SendOrderCancellation(ctx context.Context, event usecase.OrderCancelled) error
	// SendOrderShipment emails the customer of an order on its way to them.
	SendOrderShipment(ctx context.Context, event usecase.OrderShipped) error
	// SendOrderDelivery emails the customer of an order that reached them.
	SendOrderDelivery(ctx context.Context, event usecase.OrderDelivered) error
	// SendOrderRefund emails the customer of a cancelled order whose money went back.
	SendOrderRefund(ctx context.Context, event usecase.OrderRefunded) error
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

// Handle emails the customer of an order that was paid, cancelled, shipped, delivered or refunded. It returns nil for
// an event of any other type, which does not concern the module, and an error for a payload that is not its type's and
// for a use case that fails, so the event is delivered again.
func (h *Handler) Handle(ctx context.Context, record stream.Record) error {
	switch record.Event.Type {
	case contract.TypeOrderPaid:
		return h.orderPaid(ctx, record.Event)
	case contract.TypeOrderCancelled:
		return h.orderCancelled(ctx, record.Event)
	case contract.TypeOrderShipped:
		return h.orderShipped(ctx, record.Event)
	case contract.TypeOrderDelivered:
		return h.orderDelivered(ctx, record.Event)
	case contract.TypeOrderRefunded:
		return h.orderRefunded(ctx, record.Event)
	default:
		return nil
	}
}
