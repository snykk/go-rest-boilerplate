// Package event applies what happens to orders to the carts they came from.
package event

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

//go:generate go tool mockgen -source=consumer.go -destination=consumer_mock_test.go -package=event_test

// group is the consumer group the module's replicas share, so each event is handled by one of them.
const group = "cart"

// UseCases is what the handlers need from the cart use cases. Handling an event again changes nothing.
type UseCases interface {
	// RemoveOrdered takes the ordered units out of the account's cart.
	RemoveOrdered(ctx context.Context, event usecase.OrderPlaced) error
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

// Handle takes the units of a placed order out of the cart. It returns nil for an event of any other type, which does
// not concern the module, and an error for a payload that is not its type's and for a use case that fails, so the event
// is delivered again.
func (h *Handler) Handle(ctx context.Context, record stream.Record) error {
	switch record.Event.Type {
	case contract.TypeOrderPlaced:
		return h.orderPlaced(ctx, record.Event)
	default:
		return nil
	}
}
