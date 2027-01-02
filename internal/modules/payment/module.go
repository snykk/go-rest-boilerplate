// Package payment is the payment module: it takes the money for the store's orders through a payment provider, whose
// webhooks say what became of each payment. Its layers are wired together here; the rest of the application sees only
// Module.
package payment

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/order"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/postgres"
	paymentcron "github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpclient"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the payment module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the order module, which the module reads as Streams says.
	Redis   *goredis.Client
	Streams stream.Config
	Log     *slog.Logger
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
	// Propagator carries the trace of a call to the provider in the request's headers.
	Propagator propagation.TextMapPropagator
	// Publisher takes the module's events to their stream, as Outbox says.
	Publisher *stream.Publisher
	Outbox    outbox.Config
	// Order tells what an order costs.
	Order  order.API
	Config Config
}

// Module serves the payment endpoints and the provider's webhooks, and has the module's scheduled job, the relay of its
// events and its reaction to orders.
type Module struct {
	rest     *rest.Handler
	payments *metered
	relay    *outbox.Relay
	consumer *stream.Consumer
	log      *slog.Logger
}

// New builds the payment module over deps.
func New(deps Deps) *Module {
	client := httpclient.New(deps.Config.Call, deps.Log, deps.Tracers, deps.Meters, deps.Propagator)
	payments := newMetered(usecase.NewPaymentUsecase(usecase.PaymentDeps{
		Payments:       postgres.NewPaymentRepo(deps.Pool),
		Refunds:        postgres.NewRefundRepo(deps.Pool),
		Unit:           postgres.NewUnitOfWork(deps.Pool),
		Orders:         order.NewOrders(deps.Order),
		Provider:       fakepay.NewProvider(client, deps.Config.ProviderURL, deps.Config.ProviderAPIKey, deps.Config.Call.Timeout),
		Clock:          clock.Real{},
		IDs:            id.Generator{},
		Log:            deps.Log,
		ReconcileAfter: deps.Config.ReconcileAfter,
	}), deps.Meters)
	verifier := rest.NewVerifier(deps.Config.WebhookSecret, deps.Config.WebhookTolerance, clock.Real{})
	return &Module{
		rest:     rest.NewHandler(payments, verifier, deps.Log),
		payments: payments,
		log:      deps.Log,
		relay:    event.NewRelay(deps.Pool, postgres.OutboxTable, deps.Publisher, deps.Outbox, deps.Log, deps.Meters),
		consumer: event.NewConsumer(deps.Redis, payments, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
	}
}

// Jobs returns the module's scheduled jobs, for the application's cron runner.
func (m *Module) Jobs() []cron.Job {
	return []cron.Job{paymentcron.ReconcilePayments(m.payments, m.log)}
}

// Relay returns the component that publishes the module's events to contract.Stream.
func (m *Module) Relay() lifecycle.Component {
	return m.relay
}

// Consumer returns the component that refunds the payments that orders ask the money back of, until its context ends.
func (m *Module) Consumer() lifecycle.Component {
	return m.consumer
}

// RegisterRoutes adds the endpoints relative to the prefixes of the groups they go on. orders must let any signed-in
// account through; pay only customers, and it must also handle the Idempotency-Key header; and webhook everyone, since
// its requests carry a signature of their own.
func (m *Module) RegisterRoutes(orders, pay, webhook *httpserver.Router) {
	m.rest.Routes(orders, pay, webhook)
}
