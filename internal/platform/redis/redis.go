// Package redis opens the Redis client that every Redis-backed capability of a process shares, with tracing and
// metrics, and gives the readiness check of its server.
package redis

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/redis/go-redis/extra/redisotel/v9"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// errInvalidURL reports a URL Open cannot parse. It never carries the URL, which may hold a password.
var errInvalidURL = errors.New("parse redis URL: not a valid redis://, rediss:// or unix:// URL")

// loggerOnce installs go-redis's process-wide logger on the first call to Open.
var loggerOnce sync.Once

// Open returns a client for cfg.URL's server and database, with cfg's pool size and timeouts in place of any the
// URL's query sets; the URL's other options, such as max_retries, apply. Each command is a client span with
// tracerProvider, in the trace of the command's context and without the command's arguments; the pool's
// statistics and each command's duration are recorded with meterProvider. A command ends at the earlier of its
// context's deadline and cfg.ReadTimeout, failing when the deadline comes first; a command that waits on the
// server, such as a blocking stream read, has its own wait and ten seconds more in place of cfg.ReadTimeout.
// Cancelling a context that has no deadline does not end a command already sent. Open pings the server before it
// returns and gives up after cfg.DialTimeout. When the URL cannot be parsed or the server cannot be reached it
// returns an error that never quotes the URL, and leaves nothing open. The client is safe for concurrent use; the
// caller closes it.
//
// The first call to Open in a process also routes go-redis's own messages, such as a failed dial, through log
// instead of stderr: each is a WARN record, logged with the context go-redis passes, with the message
// "redis client message" and the text in the attribute message. go-redis holds one logger for the whole process,
// so this applies to every go-redis client in it, and later calls to Open keep the first call's log.
func Open(ctx context.Context, cfg Config, log *slog.Logger, tracerProvider trace.TracerProvider,
	meterProvider metric.MeterProvider) (*goredis.Client, error) {
	loggerOnce.Do(func() { goredis.SetLogger(slogLogger{log: log}) })

	options, err := goredis.ParseURL(cfg.URL.Reveal())
	if err != nil {
		return nil, errInvalidURL
	}
	options.PoolSize = cfg.PoolSize
	options.DialTimeout = cfg.DialTimeout
	options.ReadTimeout = cfg.ReadTimeout
	options.WriteTimeout = cfg.ReadTimeout
	options.ContextTimeoutEnabled = true

	client := goredis.NewClient(options)
	if err := instrument(client, tracerProvider, meterProvider); err != nil {
		return nil, errors.Join(err, client.Close())
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.DialTimeout)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("ping redis: %w", err), client.Close())
	}
	return client, nil
}

// Check returns the readiness check named redis, which passes while client's server answers a PING.
func Check(client *goredis.Client) httpserver.Check {
	return httpserver.Check{
		Name: "redis",
		Probe: func(ctx context.Context) error {
			return client.Ping(ctx).Err()
		},
	}
}

// slogLogger writes go-redis's own messages through log, as the first call to Open describes.
type slogLogger struct {
	log *slog.Logger
}

// Printf writes the message that format and args give as one WARN record.
func (l slogLogger) Printf(ctx context.Context, format string, args ...any) {
	l.log.WarnContext(ctx, "redis client message", slog.String("message", fmt.Sprintf(format, args...)))
}

func instrument(client *goredis.Client, tracerProvider trace.TracerProvider,
	meterProvider metric.MeterProvider) error {
	if err := redisotel.InstrumentTracing(client,
		redisotel.WithTracerProvider(tracerProvider),
		redisotel.WithDBStatement(false)); err != nil {
		return fmt.Errorf("trace redis commands: %w", err)
	}
	if err := redisotel.InstrumentMetrics(client, redisotel.WithMeterProvider(meterProvider)); err != nil {
		return fmt.Errorf("record redis metrics: %w", err)
	}
	return nil
}
