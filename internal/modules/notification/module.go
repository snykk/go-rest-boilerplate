// Package notification is the notification module: the emails that tell customers what happened to their orders, and
// that a product they wait for is available again. Its layers are wired together here; the rest of the application sees
// only Module.
package notification

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/mail"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/postgres"
	notificationcron "github.com/snykk/go-rest-boilerplate/internal/modules/notification/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the notification module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the order and inventory modules, which the module reads as Streams says.
	Redis   *goredis.Client
	Streams stream.Config
	Log     *slog.Logger
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
	// Mail sends the emails, in the name of Service, which they show.
	Mail    mailer.Sender
	Service string
	// Account tells whom an email goes to, and Catalog what products are called: the APIs of those modules.
	Account account.API
	Catalog catalog.API
}

// Module sends the emails, in reaction to events and in a scheduled job, and serves the endpoints of stock alerts.
type Module struct {
	rest          *rest.Handler
	notifications *usecase.NotificationUsecase
	orders        *stream.Consumer
	stock         *stream.Consumer
	log           *slog.Logger
}

// New builds the notification module over deps. It returns an error when an email template is broken.
func New(deps Deps) (*Module, error) {
	mails, err := mail.NewMail(deps.Mail, deps.Service)
	if err != nil {
		return nil, err
	}
	notifications := usecase.NewNotificationUsecase(usecase.Deps{
		Customers: account.NewCustomers(deps.Account),
		Products:  catalog.NewProducts(deps.Catalog),
		Mail:      mails,
		Inbox:     postgres.NewInbox(deps.Pool),
		Alerts:    postgres.NewAlertRepo(deps.Pool),
		Clock:     clock.Real{},
		Log:       deps.Log,
	})
	return &Module{
		rest:          rest.NewHandler(notifications, deps.Log),
		notifications: notifications,
		orders:        event.NewConsumer(deps.Redis, notifications, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
		stock:         event.NewStockConsumer(deps.Redis, notifications, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
		log:           deps.Log,
	}, nil
}

// Jobs returns the module's scheduled jobs, for the application's cron runner.
func (m *Module) Jobs() []cron.Job {
	return []cron.Job{notificationcron.SendStockAlerts(m.notifications, m.log)}
}

// Consumers returns the components that handle events until their context ends: one emails customers about what happens
// to their orders, the other makes the alerts of a product that became available due.
func (m *Module) Consumers() []lifecycle.Component {
	return []lifecycle.Component{m.orders, m.stock}
}

// RegisterRoutes adds the endpoints of stock alerts relative to the prefix of customer, which must let only signed-in
// customers through.
func (m *Module) RegisterRoutes(customer *httpserver.Router) {
	m.rest.Routes(customer)
}
