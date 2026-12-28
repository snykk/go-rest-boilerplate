// Package voucher is the voucher module: the discounts staff offer, and the uses of them that orders hold until they
// are paid or cancelled. Its layers are wired together here; the rest of the application sees only Module.
package voucher

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	vouchercron "github.com/snykk/go-rest-boilerplate/internal/modules/voucher/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/transport/event"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// Deps are what the voucher module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis carries the events of the order module, which the module reads as Streams says.
	Redis   *goredis.Client
	Streams stream.Config
	Log     *slog.Logger
	Tracers trace.TracerProvider
	Meters  metric.MeterProvider
	Config  Config
}

// Module serves the voucher endpoints, the API other modules call, the module's scheduled job and its reactions to
// orders.
type Module struct {
	rest     *rest.Handler
	holds    *metered
	consumer *stream.Consumer
	log      *slog.Logger
}

// New builds the voucher module over deps.
func New(deps Deps) *Module {
	repository := postgres.NewVoucherRepo(deps.Pool)
	vouchers := usecase.NewVoucherUsecase(usecase.VoucherDeps{
		Vouchers: repository,
		Clock:    clock.Real{},
		IDs:      id.Generator{},
		PageSize: usecase.PageSize{Default: deps.Config.DefaultPageSize, Max: deps.Config.MaxPageSize},
	})
	holds := newMetered(usecase.NewHoldUsecase(usecase.HoldDeps{
		Vouchers: repository,
		Holds:    postgres.NewHoldRepo(deps.Pool),
		Unit:     postgres.NewUnitOfWork(deps.Pool),
		Clock:    clock.Real{},
		Log:      deps.Log,
	}), deps.Meters)
	return &Module{
		rest:     rest.NewHandler(vouchers, deps.Log),
		holds:    holds,
		consumer: event.NewConsumer(deps.Redis, holds, deps.Streams, deps.Log, deps.Tracers, deps.Meters),
		log:      deps.Log,
	}
}

// API returns what other modules may call on the voucher module.
func (m *Module) API() *API {
	return NewAPI(m.holds)
}

// Jobs returns the module's scheduled jobs, for the application's cron runner.
func (m *Module) Jobs() []cron.Job {
	return []cron.Job{vouchercron.ReleaseExpired(m.holds, m.log)}
}

// Consumer returns the component that applies what happens to orders to the vouchers held for them, until its context
// ends.
func (m *Module) Consumer() lifecycle.Component {
	return m.consumer
}

// RegisterRoutes adds the voucher endpoints relative to the prefix of staff, which must let only staff through.
func (m *Module) RegisterRoutes(staff *httpserver.Router) {
	m.rest.Routes(staff)
}
