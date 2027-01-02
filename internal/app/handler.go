package app

import (
	"log/slog"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
	"github.com/snykk/go-rest-boilerplate/internal/platform/telemetry"
)

// Deps are the shared resources NewService builds the application on.
type Deps struct {
	Log *slog.Logger
	// Level is Log's level, which PUT /admin/log-level changes.
	Level     *slog.LevelVar
	Pool      *pgxpool.Pool
	Redis     *goredis.Client
	Telemetry *telemetry.Providers
	// Mail takes the email the modules send, such as the account module's verification codes.
	Mail mailer.Enqueuer
	// Sender sends the email a module waits for, such as the notification module's order confirmations.
	Sender mailer.Sender
}

// newHandler returns the application's HTTP handler: the route map of routes.go, served so that a path or
// method no route takes gets a problem. Requests pass through the telemetry (a span and metrics per request),
// request ID, access log, recover, security header, CORS and body limit middleware, in that order. The access
// record redacts, besides the keys of LOG_REDACT_KEYS, the request-body keys the modules declare as secret:
// the account module's code. The health probes, /health and /ready, get no span and no metrics, and are
// logged at DEBUG. A page on another origin that CORS allows may also send Idempotency-Key, which a checkout and
// a payment require, and read Retry-After and Idempotency-Replayed.
func newHandler(config Config, deps Deps, featureModules modules) http.Handler {
	router := httpserver.NewRouter()
	routes(router, config, deps, featureModules)

	probes := []string{"/health", "/ready"}
	return httpserver.Chain(router.Handler(),
		httpserver.Instrument(deps.Telemetry.TracerProvider, deps.Telemetry.MeterProvider, deps.Telemetry.Propagator,
			probes...),
		httpserver.RequestID(),
		httpserver.AccessLog(deps.Log, config.Platform.HTTP.TrustedProxies, httpserver.RequestData{
			MaxBytes:   config.Platform.Log.BodyMaxBytes,
			RedactKeys: slices.Concat(config.Platform.Log.RedactKeys, featureModules.account.RedactKeys()),
		}, probes...),
		httpserver.Recover(deps.Log),
		httpserver.SecurityHeaders(config.Platform.Production()),
		httpserver.CORS(config.Platform.HTTP.CORSAllowedOrigins,
			httpserver.WithAllowedHeaders("Idempotency-Key"),
			httpserver.WithExposedHeaders("Retry-After", "Idempotency-Replayed"),
		),
		httpserver.BodyLimit(config.Platform.HTTP.BodyLimitBytes),
	)
}
