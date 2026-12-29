// Package ratelimit limits how often a client may call a group of routes. The limits live in Redis, so every
// replica of the API shares them, and are kept with GCRA (the generic cell rate algorithm): a key that made no
// request for a period may make a limit's rate of them at once, then one more every period divided by the rate.
//
// A limit fails open: while Redis cannot answer, every request passes, so an outage of Redis never takes the API
// down with it.
package ratelimit

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	redisrate "github.com/go-redis/redis_rate/v10"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// instrumentationName is the instrumentation scope of the limits' metrics.
const instrumentationName = "github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"

// redisTimeout bounds the check of one request against Redis.
const redisTimeout = 500 * time.Millisecond

// KeyFunc returns the key a request is counted under, such as its client's address.
type KeyFunc func(r *http.Request) string

// ByIP keys a request by its client's address, ip:<address>, as httpserver.ClientIP finds it: X-Forwarded-For is
// believed only from a peer inside trusted.
func ByIP(trusted []netip.Prefix) KeyFunc {
	return func(r *http.Request) string {
		return "ip:" + httpserver.ClientIP(r, trusted)
	}
}

// ByCaller keys a request by its caller, caller:<ID>, the ID of the principal auth.Authenticate put in its
// context. A request without a principal, or with an empty ID, is keyed as ByIP keys it without trusted proxies:
// by the address of its connection, ip:<address>.
func ByCaller() KeyFunc {
	return func(r *http.Request) string {
		if principal, ok := auth.PrincipalFrom(r.Context()); ok && principal.ID != "" {
			return "caller:" + principal.ID
		}
		return "ip:" + httpserver.ClientIP(r, nil)
	}
}

// Middleware limits each key to limit: it counts a request under the key ratelimit:<name>:<key(r)>, which
// redis_rate stores in Redis as rate:ratelimit:<name>:<key(r)>, and passes it on while the key is within limit.
// A request over the limit is answered 429 rate_limited with Retry-After, the whole seconds until the key may
// make one more, and counted in the counter rate_limited_total of meterProvider, with the attribute group, name.
// The Middlewares of one name share their counts, so each name has one limit.
//
// Each check has 500ms. When Redis fails or does not answer in time, the request is passed on: Middleware logs a
// WARN "rate limit check failed" with group, error and error_stack through log, and counts the request in
// ratelimit_errors_total, with the attribute group, instead. Middleware panics when limit's Rate or Period is not
// positive, as ParseLimit ensures.
func Middleware(client *goredis.Client, name string, limit Limit, key KeyFunc, log *slog.Logger,
	meterProvider metric.MeterProvider) httpserver.Middleware {
	if limit.Rate < 1 || limit.Period <= 0 {
		panic("ratelimit: limit " + name + " needs a positive Rate and Period")
	}

	meter := meterProvider.Meter(instrumentationName)
	g := &guard{
		limiter: redisrate.NewLimiter(client),
		name:    name,
		limit: redisrate.Limit{
			Rate:   limit.Rate,
			Burst:  limit.Rate,
			Period: limit.Period,
		},
		key:     key,
		log:     log,
		limited: counter(meter, "rate_limited_total", "Requests refused by a rate limit, by group."),
		failed: counter(meter, "ratelimit_errors_total",
			"Rate limit checks that failed, by group; their requests were passed on."),
		group: metric.WithAttributes(attribute.String("group", name)),
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			g.serve(w, r, next)
		})
	}
}

// guard is the limit of one Middleware.
type guard struct {
	limiter *redisrate.Limiter
	name    string
	limit   redisrate.Limit
	key     KeyFunc
	log     *slog.Logger
	limited metric.Int64Counter
	failed  metric.Int64Counter
	group   metric.AddOption
}

// serve passes r on to next when its key is within the limit or the check fails, and refuses it otherwise.
func (g *guard) serve(w http.ResponseWriter, r *http.Request, next http.Handler) {
	result, err := g.allow(r.Context(), "ratelimit:"+g.name+":"+g.key(r))
	if err != nil {
		g.failed.Add(r.Context(), 1, g.group)
		g.log.LogAttrs(r.Context(), slog.LevelWarn, "rate limit check failed", failureAttrs(g.name, err)...)
		next.ServeHTTP(w, r)
		return
	}
	if result.Allowed > 0 {
		next.ServeHTTP(w, r)
		return
	}

	g.limited.Add(r.Context(), 1, g.group)
	w.Header().Set("Retry-After", strconv.Itoa(wholeSeconds(result.RetryAfter)))
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusTooManyRequests,
		Code:   "rate_limited",
		Detail: "too many requests; retry after the number of seconds in the Retry-After header",
	})
}

// allow counts one request under key in Redis, and returns whether the limit lets it through.
func (g *guard) allow(ctx context.Context, key string) (*redisrate.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()

	result, err := g.limiter.Allow(ctx, key, g.limit)
	if err != nil {
		return nil, errstack.Wrap(err, "check rate limit")
	}
	return result, nil
}

// failureAttrs returns the attributes of a failed check of the limit name: group, error and, when err carries
// errstack frames, error_stack.
func failureAttrs(name string, err error) []slog.Attr {
	attrs := []slog.Attr{
		slog.String("group", name),
		slog.String("error", err.Error()),
	}
	if frames := errstack.Frames(err); frames != nil {
		attrs = append(attrs, slog.Any("error_stack", frames))
	}
	return attrs
}

// wholeSeconds returns d in whole seconds, rounded up, and at least 1.
func wholeSeconds(d time.Duration) int {
	return max(1, int(math.Ceil(d.Seconds())))
}

// counter returns the counter name of meter, handing an error to OpenTelemetry's error handler.
func counter(meter metric.Meter, name, description string) metric.Int64Counter {
	made, err := meter.Int64Counter(name,
		metric.WithDescription(description),
		metric.WithUnit("{request}"))
	if err != nil {
		otel.Handle(err)
	}
	return made
}
