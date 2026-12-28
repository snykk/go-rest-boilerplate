// Package cart is the cart module: what each customer means to order. Its layers are wired together here; the rest of
// the application sees only Module.
package cart

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/gateway/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Deps are what the cart module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger
	// Catalog tells what the store sells and at what price: the catalog module's API.
	Catalog catalog.API
}

// Module serves the cart endpoints and the API other modules call.
type Module struct {
	rest  *rest.Handler
	carts *usecase.CartUsecase
}

// New builds the cart module over deps.
func New(deps Deps) *Module {
	carts := usecase.NewCartUsecase(usecase.Deps{
		Carts:    postgres.NewCartRepo(deps.Pool),
		Unit:     postgres.NewUnitOfWork(deps.Pool),
		Products: catalog.NewProducts(deps.Catalog),
		Clock:    clock.Real{},
	})
	return &Module{rest: rest.NewHandler(carts, deps.Log), carts: carts}
}

// API returns what other modules may call on the cart module.
func (m *Module) API() *API {
	return NewAPI(m.carts)
}

// RegisterRoutes adds the cart endpoints relative to the prefix of customer, which must let only signed-in customers
// through.
func (m *Module) RegisterRoutes(customer *httpserver.Router) {
	m.rest.Routes(customer)
}
