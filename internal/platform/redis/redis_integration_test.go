//go:build integration

package redis_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/redis"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

// settingsFor returns a configuration for url with a pool of two connections and timeouts of a second.
func settingsFor(url string) redis.Config {
	return redis.Config{
		URL:         config.NewSecret(url),
		PoolSize:    2,
		DialTimeout: time.Second,
		ReadTimeout: time.Second,
	}
}

// urlOf returns the URL of client's server and database.
func urlOf(client *goredis.Client) string {
	options := client.Options()
	return fmt.Sprintf("redis://%s/%d", options.Addr, options.DB)
}

// fixedURL returns a function that gives url whatever the server.
func fixedURL(url string) func(*goredis.Client) string {
	return func(*goredis.Client) string { return url }
}

// stallingProxy returns the URL of server's database behind a TCP proxy that relays both ways until stall is set,
// then drops the server's replies: a server that takes commands and never answers.
func stallingProxy(t *testing.T, server *goredis.Client, stall *atomic.Bool) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen = %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			downstream, err := listener.Accept()
			if err != nil {
				return
			}
			upstream, err := net.Dial("tcp", server.Options().Addr)
			if err != nil {
				_ = downstream.Close()
				continue
			}
			go func() {
				_, _ = io.Copy(upstream, downstream)
				_ = upstream.Close()
			}()
			go relayReplies(upstream, downstream, stall)
		}
	}()
	return fmt.Sprintf("redis://%s/%d", listener.Addr(), server.Options().DB)
}

// relayReplies copies upstream's bytes to downstream, dropping them while stall is set, until either side closes.
func relayReplies(upstream, downstream net.Conn, stall *atomic.Bool) {
	defer func() { _ = downstream.Close() }()
	buffer := make([]byte, 4096)
	for {
		n, err := upstream.Read(buffer)
		if err != nil {
			return
		}
		if stall.Load() {
			continue
		}
		if _, err := downstream.Write(buffer[:n]); err != nil {
			return
		}
	}
}

// syncBuffer collects log records that go-redis's goroutines may write while the test reads them.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// take returns the lines written so far and empties the buffer.
func (b *syncBuffer) take() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(b.buf.String()), "\n")
	b.buf.Reset()
	if lines[0] == "" {
		return nil
	}
	return lines
}

// redisMessages returns the message attribute of each WARN "redis client message" record in logs, failing the
// test on a line that is not a JSON record.
func redisMessages(t *testing.T, logs *syncBuffer) []string {
	t.Helper()
	var messages []string
	for _, line := range logs.take() {
		var record struct {
			Level   string
			Msg     string
			Message string
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is not a JSON record: %v", line, err)
		}
		if record.Level == "WARN" && record.Msg == "redis client message" {
			messages = append(messages, record.Message)
		}
	}
	return messages
}

// metricNames returns the names of the metrics reader has collected.
func metricNames(t *testing.T, reader *sdkmetric.ManualReader) map[string]bool {
	t.Helper()
	var collected metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &collected); err != nil {
		t.Fatalf("Collect = %v", err)
	}
	names := map[string]bool{}
	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			names[metric.Name] = true
		}
	}
	return names
}

// Open returns a client on the configured server and database that answers commands, records each command as a
// client span in the trace of its context, without the command's arguments, and records the pool's metrics. It
// refuses a server it cannot reach within the dial timeout, and a URL it cannot parse without quoting it. The
// first Open routes go-redis's own messages through its logger, so a failed dial is a WARN record in that
// logger's JSON rather than a line on stderr.
func TestOpen(t *testing.T) {
	const value = "a-stored-value"
	var logs syncBuffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	tCases := []struct {
		name        string
		url         func(server *goredis.Client) string
		wantErr     bool
		wantMessage string
	}{
		{name: "the test's server and database answer commands", url: urlOf},
		{
			name:        "a closed port is refused within the dial timeout, and go-redis's report is a log record",
			url:         fixedURL("redis://127.0.0.1:1/0"),
			wantErr:     true,
			wantMessage: "failed to dial",
		},
		{
			name:    "a URL that does not parse is refused without quoting it",
			url:     fixedURL("redis://:" + password + "@cache.example.com:port/0"),
			wantErr: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			server := testenv.Redis(t)
			settings := settingsFor(tc.url(server))
			logs.take()
			spans := tracetest.NewSpanRecorder()
			tracerProvider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
			reader := sdkmetric.NewManualReader()
			meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			start := time.Now()

			client, err := redis.Open(t.Context(), settings, log, tracerProvider, meterProvider)

			messages := redisMessages(t, &logs)
			if tc.wantMessage == "" && len(messages) > 0 {
				t.Errorf("go-redis logged %q, want nothing", messages)
			}
			if tc.wantMessage != "" && !slices.ContainsFunc(messages, func(message string) bool {
				return strings.Contains(message, tc.wantMessage)
			}) {
				t.Errorf("go-redis records = %q, want one containing %q; Open installs go-redis's logger once per "+
					"process, so TestOpen must be the first test of its binary to call Open", messages, tc.wantMessage)
			}
			if tc.wantErr {
				if err == nil {
					_ = client.Close()
					t.Fatal("Open = nil error, want one")
				}
				if took := time.Since(start); took > settings.DialTimeout {
					t.Errorf("Open took %v, want at most the dial timeout %v", took, settings.DialTimeout)
				}
				if strings.Contains(err.Error(), password) {
					t.Errorf("Open error = %q, want it without the URL's password", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Open = %v", err)
			}
			t.Cleanup(func() { _ = client.Close() })
			if pong, err := client.Ping(t.Context()).Result(); err != nil || pong != "PONG" {
				t.Fatalf("Ping = %q, %v; want PONG", pong, err)
			}
			ctx, request := tracerProvider.Tracer("test").Start(t.Context(), "request")

			err = client.Set(ctx, "key", value, 0).Err()
			request.End()

			if err != nil {
				t.Fatalf("Set = %v", err)
			}
			if got, err := server.Get(t.Context(), "key").Result(); err != nil || got != value {
				t.Errorf("Get on the configured database = %q, %v; want %q", got, err, value)
			}
			var set sdktrace.ReadOnlySpan
			for _, span := range spans.Ended() {
				if span.Name() == "set" {
					set = span
				}
			}
			if set == nil {
				t.Fatalf("no span named set among %d", len(spans.Ended()))
			}
			if set.SpanKind() != trace.SpanKindClient {
				t.Errorf("kind = %s, want client", set.SpanKind())
			}
			if set.SpanContext().TraceID() != request.SpanContext().TraceID() {
				t.Errorf("trace ID = %s, want the caller's %s", set.SpanContext().TraceID(), request.SpanContext().TraceID())
			}
			for _, keyValue := range set.Attributes() {
				if strings.Contains(keyValue.Value.String(), value) {
					t.Errorf("attribute %s = %q, want no command argument recorded", keyValue.Key, keyValue.Value.String())
				}
			}
			names := metricNames(t, reader)
			for _, want := range []string{"db.client.connections.usage", "db.client.connections.use_time"} {
				if !names[want] {
					t.Errorf("metric %s missing among %v", want, names)
				}
			}
		})
	}
}

// Check is the readiness check named redis: it passes while the server answers, fails once the client is closed,
// and, on a client from Open, fails by the probe's context deadline when the server stops answering, however
// long the read timeout.
func TestCheck(t *testing.T) {
	const deadline = 200 * time.Millisecond
	tCases := []struct {
		name    string
		closed  bool
		stalled bool
		wantErr error
	}{
		{name: "an open client passes"},
		{name: "a closed client fails", closed: true, wantErr: goredis.ErrClosed},
		{
			name:    "a server that stops answering fails at the probe's deadline",
			stalled: true,
			wantErr: context.DeadlineExceeded,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var stall atomic.Bool
			settings := settingsFor(stallingProxy(t, testenv.Redis(t), &stall))
			settings.ReadTimeout = 5 * time.Second
			client, err := redis.Open(t.Context(), settings, slog.New(slog.DiscardHandler),
				tracenoop.NewTracerProvider(), metricnoop.NewMeterProvider())
			if err != nil {
				t.Fatalf("Open = %v", err)
			}
			t.Cleanup(func() { _ = client.Close() })
			if tc.closed {
				_ = client.Close()
			}
			stall.Store(tc.stalled)
			ctx, cancel := context.WithTimeout(t.Context(), deadline)
			defer cancel()
			check := redis.Check(client)
			start := time.Now()

			err = check.Probe(ctx)

			if check.Name != "redis" {
				t.Errorf("Check name = %q, want redis", check.Name)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("Check probe = %v, want %v", err, tc.wantErr)
			}
			if took := time.Since(start); took > time.Second {
				t.Errorf("Check probe took %v, want under 1s with a %v deadline", took, deadline)
			}
		})
	}
}
