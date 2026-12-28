// Package inventory is the inventory module: how many units of each product the store has, and the units it holds for
// orders until they are paid or cancelled. Its layers are wired together here; the rest of the application sees only
// Module.
package inventory

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	inventorycron "github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/cron"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Deps are what the inventory module takes from the application.
type Deps struct {
	Pool   *pgxpool.Pool
	Log    *slog.Logger
	Meters metric.MeterProvider
	// Catalog is the catalog module's API.
	Catalog catalog.API
}

// Module serves the stock endpoints, the API other modules call and the module's scheduled job.
type Module struct {
	rest         *rest.Handler
	reservations *metered
	log          *slog.Logger
}

// New builds the inventory module over deps.
func New(deps Deps) *Module {
	stock := usecase.NewStockUsecase(postgres.NewStockRepo(deps.Pool), catalog.NewProducts(deps.Catalog))
	reservations := usecase.NewReservationUsecase(usecase.ReservationDeps{
		Reservations: postgres.NewReservationRepo(deps.Pool),
		Unit:         postgres.NewUnitOfWork(deps.Pool),
		Clock:        clock.Real{},
		Log:          deps.Log,
	})
	return &Module{
		rest:         rest.NewHandler(stock, deps.Log),
		reservations: newMetered(reservations, deps.Meters),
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

// RegisterRoutes adds the stock endpoints relative to the groups' prefixes: the read to read, which serves anyone, and
// the count to write, which must let only staff through.
func (m *Module) RegisterRoutes(read, write *httpserver.Router) {
	m.rest.Routes(read, write)
}
