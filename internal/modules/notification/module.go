// Package notification is the notification module: the emails that tell customers what happened to their orders. Its
// layers are wired together here; the rest of the application sees only Module.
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
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the notification module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the order module, which the module reads as Streams says.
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

// Module sends the emails. It has no endpoints.
type Module struct {
	consumer *stream.Consumer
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
		Log:       deps.Log,
	})
	return &Module{
		consumer: event.NewConsumer(deps.Redis, notifications, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
	}, nil
}

// Consumer returns the component that emails customers about what happens to their orders, until its context ends.
func (m *Module) Consumer() lifecycle.Component {
	return m.consumer
}
