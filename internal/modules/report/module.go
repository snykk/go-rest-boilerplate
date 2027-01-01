// Package report is the report module: what the store sold and gave back, day by day, kept from the events of the order
// module. Its layers are wired together here; the rest of the application sees only Module.
package report

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the report module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the order module, which the module reads as Streams says.
	Redis   *goredis.Client
	Streams stream.Config
	Log     *slog.Logger
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
}

// Module serves the report endpoints and keeps the report up to date with what happens to orders.
type Module struct {
	rest     *rest.Handler
	consumer *stream.Consumer
}

// New builds the report module over deps.
func New(deps Deps) *Module {
	reports := usecase.NewReportUsecase(usecase.ReportDeps{
		Sales: postgres.NewSalesRepo(deps.Pool),
		Unit:  postgres.NewUnitOfWork(deps.Pool),
		Clock: clock.Real{},
	})
	return &Module{
		rest:     rest.NewHandler(reports, deps.Log),
		consumer: event.NewConsumer(deps.Redis, reports, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
	}
}

// Consumer returns the component that counts what happens to orders in the report, until its context ends.
func (m *Module) Consumer() lifecycle.Component {
	return m.consumer
}

// RegisterRoutes adds the report endpoints relative to the prefix of staff, which must let only staff through.
func (m *Module) RegisterRoutes(staff *httpserver.Router) {
	m.rest.Routes(staff)
}
