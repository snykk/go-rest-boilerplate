// Package inventory is the inventory module: how many units of each product the store has, and the units it holds for
// orders until they are paid or cancelled. Its layers are wired together here; the rest of the application sees only
// Module.
package inventory

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	inventorycron "github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the inventory module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the order module, which the module reads as Streams says.
	Redis   *goredis.Client
	Streams stream.Config
	Log     *slog.Logger
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
	// Publisher takes the module's events to their stream, as Outbox says.
	Publisher *stream.Publisher
	Outbox    outbox.Config
	// Catalog is the catalog module's API.
	Catalog catalog.API
}

// Module serves the stock endpoints and the API other modules call, and has the module's scheduled job, the relay of
// its events and its reactions to orders.
type Module struct {
	rest         *rest.Handler
	reservations *metered
	relay        *outbox.Relay
	consumer     *stream.Consumer
	log          *slog.Logger
}

// New builds the inventory module over deps.
func New(deps Deps) *Module {
	unit := postgres.NewUnitOfWork(deps.Pool)
	stock := usecase.NewStockUsecase(usecase.StockDeps{
		Stock:    postgres.NewStockRepo(deps.Pool),
		Products: catalog.NewProducts(deps.Catalog),
		Unit:     unit,
		Clock:    clock.Real{},
		IDs:      id.Generator{},
	})
	reservations := newMetered(usecase.NewReservationUsecase(usecase.ReservationDeps{
		Reservations: postgres.NewReservationRepo(deps.Pool),
		Unit:         unit,
		Clock:        clock.Real{},
		IDs:          id.Generator{},
		Log:          deps.Log,
	}), deps.Meters)
	return &Module{
		rest:         rest.NewHandler(stock, deps.Log),
		reservations: reservations,
		relay:        event.NewRelay(deps.Pool, postgres.OutboxTable, deps.Publisher, deps.Outbox, deps.Log, deps.Meters),
		consumer:     event.NewConsumer(deps.Redis, reservations, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
		log:          deps.Log,
	}
}

// API returns what other modules may call on the inventory module.
func (m *Module) API() *API {
	return NewAPI(m.reservations)
}

// Jobs returns the module's scheduled jobs, for the application's cron runner.
func (m *Module) Jobs() []cron.Job {
	return []cron.Job{inventorycron.ReleaseExpired(m.reservations, m.log)}
}

// Relay returns the component that publishes the module's events to contract.Stream.
func (m *Module) Relay() lifecycle.Component {
	return m.relay
}

// Consumer returns the component that applies what happens to orders to the stock reserved for them, until its context
// ends.
func (m *Module) Consumer() lifecycle.Component {
	return m.consumer
}

// RegisterRoutes adds the stock endpoints relative to the groups' prefixes: the read to read, which serves anyone, and
// the count to write, which must let only staff through.
func (m *Module) RegisterRoutes(read, write *httpserver.Router) {
	m.rest.Routes(read, write)
}
