package event

import (
	"context"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

//go:generate go tool mockgen -source=stock_consumer.go -destination=stock_consumer_mock_test.go -package=event_test

// StockUseCases is what the handlers of the events about stock need from the notification use cases.
type StockUseCases interface {
	// MarkAlertsDue makes the alerts that waited for a product due. Handling the same event again changes nothing.
	MarkAlertsDue(ctx context.Context, event usecase.StockAvailable) error
}

// StockHandler handles the events about stock over the module's use cases. It is safe for concurrent use when they are.
type StockHandler struct {
	useCases StockUseCases
}

// NewStockHandler returns a StockHandler over useCases.
func NewStockHandler(useCases StockUseCases) *StockHandler {
	return &StockHandler{useCases: useCases}
}

// NewStockConsumer returns the consumer that hands the events of the inventory module's stream to a StockHandler over
// useCases.
func NewStockConsumer(
	client *goredis.Client, useCases StockUseCases, config stream.Config, log *slog.Logger,
	tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider,
) *stream.Consumer {
	return stream.NewConsumer(client, contract.Stream, group, NewStockHandler(useCases).Handle, config, log,
		tracerProvider, meterProvider)
}

// Handle makes the alerts of a product that became available due. It returns nil for an event of any other type, which
// does not concern the module, and an error for a payload that is not its type's and for a use case that fails, so the
// event is delivered again.
func (h *StockHandler) Handle(ctx context.Context, record stream.Record) error {
	if record.Event.Type != contract.TypeStockAvailable {
		return nil
	}
	return h.stockAvailable(ctx, record.Event)
}
