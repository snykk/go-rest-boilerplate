// Package catalog is the catalog module: the products of the store and the categories that group them, which staff
// manage and everyone reads. Its layers are wired together here; the rest of the application sees only Module.
package catalog

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	catalogcache "github.com/snykk/go-rest-boilerplate/internal/modules/catalog/gateway/cache"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/cache"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Deps are what the catalog module takes from the application.
type Deps struct {
	Pool *pgxpool.Pool
	// Redis keeps the module's cache. A Redis that is down slows the cached reads and breaks none.
	Redis  *goredis.Client
	Log    *slog.Logger
	Config Config
}

// Module serves the catalog endpoints and the API other modules call.
type Module struct {
	rest *rest.Handler
	api  *API
}

// New builds the catalog module over deps.
func New(deps Deps) *Module {
	products := usecase.NewProductUsecase(usecase.ProductDeps{
		Products: catalogcache.NewProductRepo(postgres.NewProductRepo(deps.Pool), cache.New(deps.Redis, "catalog"),
			catalogcache.Settings{TTL: deps.Config.CacheTTL, PageSize: deps.Config.DefaultPageSize}, deps.Log),
		Clock:    clock.Real{},
		IDs:      id.Generator{},
		Currency: deps.Config.Currency,
		PageSize: usecase.PageSize{Default: deps.Config.DefaultPageSize, Max: deps.Config.MaxPageSize},
	})
	categories := usecase.NewCategoryUsecase(postgres.NewCategoryRepo(deps.Pool), id.Generator{})
	return &Module{rest: rest.NewHandler(products, categories, deps.Log), api: NewAPI(products)}
}

// API returns what other modules may call on the catalog module.
func (m *Module) API() *API {
	return m.api
}

// RegisterRoutes adds the catalog endpoints relative to the groups' prefixes: the reads to read, which serves anyone,
// and the changes to write, which must let only staff through.
func (m *Module) RegisterRoutes(read, write *httpserver.Router) {
	m.rest.Routes(read, write)
}
