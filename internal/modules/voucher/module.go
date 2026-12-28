// Package voucher is the voucher module: the discounts staff offer, and the uses of them that orders hold until they
// are paid or cancelled. Its layers are wired together here; the rest of the application sees only Module.
package voucher

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	vouchercron "github.com/snykk/go-rest-boilerplate/internal/modules/voucher/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Deps are what the voucher module takes from the application.
type Deps struct {
	Pool   *pgxpool.Pool
	Log    *slog.Logger
	Meters metric.MeterProvider
	Config Config
}

// Module serves the voucher endpoints, the API other modules call and the module's scheduled job.
type Module struct {
	rest  *rest.Handler
	holds *metered
	log   *slog.Logger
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
	holds := usecase.NewHoldUsecase(usecase.HoldDeps{
		Vouchers: repository,
		Holds:    postgres.NewHoldRepo(deps.Pool),
		Unit:     postgres.NewUnitOfWork(deps.Pool),
		Clock:    clock.Real{},
		Log:      deps.Log,
	})
	return &Module{
		rest:  rest.NewHandler(vouchers, deps.Log),
		holds: newMetered(holds, deps.Meters),
		log:   deps.Log,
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

// RegisterRoutes adds the voucher endpoints relative to the prefix of staff, which must let only staff through.
func (m *Module) RegisterRoutes(staff *httpserver.Router) {
	m.rest.Routes(staff)
}
