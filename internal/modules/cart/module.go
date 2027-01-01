// Package cart is the cart module: what each customer means to order. Its layers are wired together here; the rest of
// the application sees only Module.
package cart

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/gateway/postgres"
	cartcron "github.com/snykk/go-rest-boilerplate/internal/modules/cart/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the cart module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the order module, which the module reads as Streams says.
	Redis   *goredis.Client
	Streams stream.Config
	Log     *slog.Logger
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
	// Catalog tells what the store sells and at what price: the catalog module's API.
	Catalog catalog.API
	Config  Config
}

// Module serves the cart endpoints and the API other modules call, and has the module's scheduled job and its reaction to
// orders.
type Module struct {
	rest     *rest.Handler
	carts    *usecase.CartUsecase
	consumer *stream.Consumer
	log      *slog.Logger
}

// New builds the cart module over deps.
func New(deps Deps) *Module {
	carts := usecase.NewCartUsecase(usecase.Deps{
		Carts:    postgres.NewCartRepo(deps.Pool),
		Unit:     postgres.NewUnitOfWork(deps.Pool),
		Products: catalog.NewProducts(deps.Catalog),
		Clock:    clock.Real{},
		TTL:      deps.Config.TTL,
	})
	return &Module{
		rest:     rest.NewHandler(carts, deps.Log),
		carts:    carts,
		log:      deps.Log,
		consumer: event.NewConsumer(deps.Redis, carts, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
	}
}

// API returns what other modules may call on the cart module.
func (m *Module) API() *API {
	return NewAPI(m.carts)
}

// Jobs returns the module's scheduled jobs, for the application's cron runner.
func (m *Module) Jobs() []cron.Job {
	return []cron.Job{cartcron.RemoveStaleCarts(m.carts, m.log)}
}

// Consumer returns the component that applies what happens to orders to the carts they came from, until its context
// ends.
func (m *Module) Consumer() lifecycle.Component {
	return m.consumer
}

// RegisterRoutes adds the cart endpoints relative to the prefix of customer, which must let only signed-in customers
// through.
func (m *Module) RegisterRoutes(customer *httpserver.Router) {
	m.rest.Routes(customer)
}
