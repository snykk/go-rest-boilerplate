package app

import (
	"net/http"
	"time"

	httpSwagger "github.com/swaggo/http-swagger/v2"

	_ "github.com/snykk/go-rest-boilerplate/api/openapi" // registers the document served at /swagger/doc.json
	accountcontract "github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/idempotency"
	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
	"github.com/snykk/go-rest-boilerplate/internal/platform/redis"
)

// webhookBodyLimit is the most bytes the body of a payment provider's webhook has.
const webhookBodyLimit = 64 << 10

// routes is the application's route map: the platform routes at the root, the operator routes under /admin when an
// admin token is configured, and every module mounted under /v1. Each client address is limited to RATE_LIMIT_PUBLIC
// requests on the module routes and, on the account module's public routes such as registration and sign-in, to
// RATE_LIMIT_LOGIN as well. A request on the signed-in group carries an access token of the account module, as the
// caller's profile needs; one on the customer group a token that carries the customer role, as the cart, writing a
// review and waiting for a product need; and one on the staff group a token that carries the staff role, as writing the
// news, managing the catalog, its stock and the vouchers, shipping orders and reading the sales report need. Each
// customer is limited to RATE_LIMIT_CHECKOUT checkouts, previews among them, and to RATE_LIMIT_PAYMENT payments; a
// checkout or a payment sent again with its Idempotency-Key gets the first answer. The payment provider's webhooks
// carry a signature instead of a token, and have no limit but the size of their body, since they all come from a few
// addresses. A group that needs its own middleware, such as authentication or a limit, is created here.
func routes(router *httpserver.Router, config Config, deps Deps, featureModules modules) {
	router.Handle(http.MethodGet, "/health", httpserver.Health())
	router.Handle(http.MethodGet, "/ready", httpserver.Ready(deps.Log, 2*time.Second, httpserver.Check{
		Name:  "database",
		Probe: deps.Pool.Ping,
	}, redis.Check(deps.Redis)))
	if config.Platform.Swagger {
		router.Handle(http.MethodGet, "/swagger/", httpSwagger.Handler(httpSwagger.URL("/swagger/doc.json")))
	}

	if token := config.Platform.Admin.Token.Reveal(); token != "" {
		operator := auth.Principal{ID: "operator", Roles: []string{"admin"}}
		admin := router.Group("/admin", auth.Authenticate(auth.StaticToken(token, operator), "Bearer", deps.Log))
		admin.Handle(http.MethodGet, "/log-level", httpserver.LogLevel(deps.Level, deps.Log))
		admin.Handle(http.MethodPut, "/log-level", httpserver.LogLevel(deps.Level, deps.Log))
	}

	byIP := ratelimit.ByIP(config.Platform.HTTP.TrustedProxies)
	limitByIP := func(name string, limit ratelimit.Limit) httpserver.Middleware {
		return ratelimit.Middleware(deps.Redis, name, limit, byIP, deps.Log, deps.Telemetry.MeterProvider)
	}
	limitByCaller := func(name string, limit ratelimit.Limit) httpserver.Middleware {
		return ratelimit.Middleware(deps.Redis, name, limit, ratelimit.ByCaller(), deps.Log, deps.Telemetry.MeterProvider)
	}

	v1 := router.Group("/v1")
	public := v1.Group("", limitByIP("public", config.RateLimit.Public))
	signIn := public.Group("", limitByIP("login", config.RateLimit.Login))
	signedIn := public.Group("", auth.Authenticate(featureModules.account.Authenticator(), "Bearer", deps.Log))
	customer := signedIn.Group("", auth.Require(auth.Role(accountcontract.RoleCustomer)))
	staff := signedIn.Group("", auth.Require(auth.Role(accountcontract.RoleStaff)))
	once := idempotency.Middleware(deps.Redis, config.Idempotency, deps.Log, deps.Telemetry.MeterProvider)
	preview := customer.Group("", limitByCaller("checkout", config.RateLimit.Checkout))
	checkout := preview.Group("", once)
	pay := customer.Group("", limitByCaller("payment", config.RateLimit.Payment), once)
	webhook := v1.Group("", httpserver.BodyLimit(webhookBodyLimit))
	featureModules.article.RegisterRoutes(public, staff)
	featureModules.account.RegisterRoutes(signIn, signedIn)
	featureModules.catalog.RegisterRoutes(public, staff)
	featureModules.inventory.RegisterRoutes(public, staff)
	featureModules.cart.RegisterRoutes(customer)
	featureModules.voucher.RegisterRoutes(staff)
	featureModules.order.RegisterRoutes(signedIn, staff, preview, checkout)
	featureModules.payment.RegisterRoutes(signedIn, pay, webhook)
	featureModules.report.RegisterRoutes(staff)
	featureModules.review.RegisterRoutes(public, customer)
	featureModules.notification.RegisterRoutes(customer)
}
