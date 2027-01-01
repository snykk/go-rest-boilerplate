// Package order is the order module: the checkout that turns a cart into an order, and what becomes of the order. Its
// layers are wired together here; the rest of the application sees only Module.
package order

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/cart"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/inventory"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/voucher"
	ordercron "github.com/snykk/go-rest-boilerplate/internal/modules/order/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the order module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the payment module, which the module reads as Streams says.
	Redis   *goredis.Client
	Streams stream.Config
	Log     *slog.Logger
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
	// Publisher takes the module's events to their stream, as Outbox says.
	Publisher *stream.Publisher
	Outbox    outbox.Config
	// The APIs of the modules a checkout asks.
	Account   account.API
	Cart      cart.API
	Catalog   catalog.API
	Inventory inventory.API
	Voucher   voucher.API
	Config    Config
}

// Module serves the checkout and the order endpoints, the API other modules call, the module's scheduled job, the relay
// of its events and its reactions to payments.
type Module struct {
	rest     *rest.Handler
	orders   *metered
	relay    *outbox.Relay
	consumer *stream.Consumer
	log      *slog.Logger
}

// New builds the order module over deps.
func New(deps Deps) *Module {
	orders := newMetered(usecase.NewOrderUsecase(usecase.OrderDeps{
		Orders:        postgres.NewOrderRepo(deps.Pool),
		Unit:          postgres.NewUnitOfWork(deps.Pool),
		Carts:         cart.NewCarts(deps.Cart),
		Products:      catalog.NewProducts(deps.Catalog),
		Addresses:     account.NewAddresses(deps.Account),
		Vouchers:      voucher.NewVouchers(deps.Voucher),
		Stock:         inventory.NewStock(deps.Inventory),
		Clock:         clock.Real{},
		IDs:           id.Generator{},
		Log:           deps.Log,
		PaymentWindow: deps.Config.PaymentWindow,
		PageSize:      usecase.PageSize{Default: deps.Config.DefaultPageSize, Max: deps.Config.MaxPageSize},
	}), deps.Meters)
	return &Module{
		rest:     rest.NewHandler(orders, deps.Log),
		orders:   orders,
		relay:    event.NewRelay(deps.Pool, postgres.OutboxTable, deps.Publisher, deps.Outbox, deps.Log, deps.Meters),
		consumer: event.NewConsumer(deps.Redis, orders, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
		log:      deps.Log,
	}
}

// API returns what other modules may call on the order module.
func (m *Module) API() *API {
	return NewAPI(m.orders)
}

// Jobs returns the module's scheduled jobs, for the application's cron runner.
func (m *Module) Jobs() []cron.Job {
	return []cron.Job{ordercron.ExpireOrders(m.orders, m.log)}
}

// Relay returns the component that publishes the module's events to contract.Stream.
func (m *Module) Relay() lifecycle.Component {
	return m.relay
}

// Consumer returns the component that applies what becomes of payments to their orders, until its context ends.
func (m *Module) Consumer() lifecycle.Component {
	return m.consumer
}

// RegisterRoutes adds the endpoints relative to the prefixes of the groups they go on. orders must let any signed-in
// account through, staff only staff, and preview and checkout only customers; checkout must also handle the
// Idempotency-Key header.
func (m *Module) RegisterRoutes(orders, staff, preview, checkout *httpserver.Router) {
	m.rest.Routes(orders, staff, preview, checkout)
}
