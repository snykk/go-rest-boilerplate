// Package review is the review module: what customers say about the products they received. Its layers are wired
// together here; the rest of the application sees only Module.
package review

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/gateway/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/gateway/order"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Deps are what the review module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
	// The APIs of the modules a review asks.
	Account account.API
	Catalog catalog.API
	Order   order.API
	Config  Config
}

// Module serves the review endpoints.
type Module struct {
	rest *rest.Handler
}

// New builds the review module over deps.
func New(deps Deps) *Module {
	reviews := usecase.NewReviewUsecase(usecase.ReviewDeps{
		Reviews:  postgres.NewReviewRepo(deps.Pool),
		Products: catalog.NewProducts(deps.Catalog),
		Orders:   order.NewOrders(deps.Order),
		Accounts: account.NewAccounts(deps.Account),
		Clock:    clock.Real{},
		IDs:      id.Generator{},
		PageSize: usecase.PageSize{Default: deps.Config.DefaultPageSize, Max: deps.Config.MaxPageSize},
	})
	return &Module{rest: rest.NewHandler(reviews, deps.Log)}
}

// RegisterRoutes adds the review endpoints relative to the prefixes of the groups they go on. read may let anyone
// through, and write only customers.
func (m *Module) RegisterRoutes(read, write *httpserver.Router) {
	m.rest.Routes(read, write)
}
