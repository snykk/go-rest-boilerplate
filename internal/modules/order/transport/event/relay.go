// Package event publishes the order module's events, and applies what became of payments to their orders.
package event

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// NewRelay returns the relay that publishes the events waiting in the outbox table table to contract.Stream.
func NewRelay(
	pool *pgxpool.Pool, table string, publisher *stream.Publisher, config outbox.Config, log *slog.Logger,
	meterProvider metric.MeterProvider,
) *outbox.Relay {
	return outbox.NewRelay(pool, table, publisher.To(contract.Stream), config, log, meterProvider)
}
