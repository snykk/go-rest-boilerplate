package httpclient_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpclient"
)

const (
	userSecret     = "user-secret"
	querySecret    = "query-secret"
	headerSecret   = "header-secret"
	bodySecret     = "body-secret"
	responseSecret = "response-secret"
)

// bodyKind is the body a test request carries.
type bodyKind int

const (
	noBody bodyKind = iota
	replayableBody
	opaqueBody
)

// reply is how the test server answers one request: with a status, by a redirect, by dropping the connection, or
// by stalling until the client gives up.
type reply struct {
	status   int
	redirect bool
	drop     bool
	stall    bool
}

// answer returns the reply with status and a body.
func answer(status int) reply {
	return reply{status: status}
}

// redirected returns the reply that sends the client to /v1/moved, with a secret in the query.
func redirected() reply {
	return reply{redirect: true}
}

// dropped returns the reply that closes the connection without an answer.
func dropped() reply {
	return reply{drop: true}
}

// stalled returns the reply that answers only once the client has gone.
func stalled() reply {
	return reply{stall: true}
}

// settingsWith returns the tests' configuration, a timeout of 250ms, 2 retries and a backoff of 20ms, changed by
// change.
func settingsWith(change func(c *httpclient.Config)) httpclient.Config {
	settings := httpclient.Config{
		Timeout: 250 * time.Millisecond,
		Retries: 2,
		Backoff: 20 * time.Millisecond,
	}
	if change != nil {
		change(&settings)
	}
	return settings
}

// fixture is a test server that answers each request with the next of its replies, and a client of it, with the
// client's logs and spans.
type fixture struct {
	server         *httptest.Server
	client         *httpclient.Client
	logs           *bytes.Buffer
	spans          *tracetest.SpanRecorder
	tracerProvider *sdktrace.TracerProvider
	mu             sync.Mutex
	replies        []reply
	requests       []received
}

// received is a request as the test server saw it.
type received struct {
	query       string
	traceparent string
	body        string
	arrived     time.Time
}

// newFixture returns a fixture with a client of cfg whose server answers the requests with replies, then with 200.
// The server closes every connection after its answer, so the transport never resends a request on its own.
func newFixture(t *testing.T, cfg httpclient.Config, replies []reply) *fixture {
	spans := tracetest.NewSpanRecorder()
	f := &fixture{
		logs:           &bytes.Buffer{},
		spans:          spans,
		tracerProvider: sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		replies:        replies,
	}
	f.server = httptest.NewUnstartedServer(http.HandlerFunc(f.serve))
	f.server.Config.SetKeepAlivesEnabled(false)
	f.server.Start()
	t.Cleanup(f.server.Close)

	log := slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.client = httpclient.New(cfg, log, f.tracerProvider, metricnoop.NewMeterProvider(), propagation.TraceContext{})
	return f
}

// serve records the request, and answers it with the next reply.
func (f *fixture) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	next := answer(http.StatusOK)
	if seen := len(f.requests); seen < len(f.replies) {
		next = f.replies[seen]
	}
	f.requests = append(f.requests, received{
		query:       r.URL.RawQuery,
		traceparent: r.Header.Get("Traceparent"),
		body:        string(body),
		arrived:     time.Now(),
	})
	f.mu.Unlock()

	switch {
	case next.redirect:
		http.Redirect(w, r, "/v1/moved?token="+querySecret, http.StatusTemporaryRedirect)
	case next.drop:
		if conn, _, err := http.NewResponseController(w).Hijack(); err == nil {
			_ = conn.Close()
		}
	case next.stall:
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	default:
		w.WriteHeader(next.status)
		_, _ = io.WriteString(w, responseSecret)
	}
}

// received returns the requests the server has seen.
func (f *fixture) received() []received {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

// request returns a request of method to the server, carrying a secret in its URL's user information and query, its
// header and, as kind says, its body.
func (f *fixture) request(t *testing.T, ctx context.Context, method string, kind bodyKind) *http.Request {
	t.Helper()
	var body io.Reader
	switch kind {
	case replayableBody:
		body = strings.NewReader(bodySecret)
	case opaqueBody:
		body = io.MultiReader(strings.NewReader(bodySecret))
	}
	address := strings.Replace(f.server.URL, "http://", "http://"+userSecret+"@", 1)
	r, err := http.NewRequestWithContext(ctx, method, address+"/v1/charges?token="+querySecret, body)
	if err != nil {
		t.Fatalf("NewRequestWithContext = %v", err)
	}
	r.Header.Set("X-Api-Key", headerSecret)
	return r
}

// clientSpans returns the ended client spans.
func (f *fixture) clientSpans() []sdktrace.ReadOnlySpan {
	var found []sdktrace.ReadOnlySpan
	for _, span := range f.spans.Ended() {
		if span.SpanKind() == trace.SpanKindClient {
			found = append(found, span)
		}
	}
	return found
}

// urlOf returns the attribute url.full of span, or "" when it has none.
func urlOf(span sdktrace.ReadOnlySpan) string {
	for _, attr := range span.Attributes() {
		if attr.Key == "url.full" {
			return attr.Value.AsString()
		}
	}
	return ""
}

// records returns the client's log records, each with its attributes as JSON values.
func (f *fixture) records(t *testing.T) []map[string]any {
	t.Helper()
	var found []map[string]any
	for line := range strings.Lines(f.logs.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		found = append(found, record)
	}
	return found
}

// Do sends a request once, and again after a network error, a timeout or a 502, 503 or 504 when the caller marks
// it idempotent and its body can be sent again, at most Retries more times and waiting at least the backoff,
// doubled for each retry, in between. It returns the last attempt's response or error, and stops waiting when the
// request's context ends. Each request it sends, an attempt or a redirect it follows, carries the trace context of a
// client span in the caller's trace, and each call is one log record, at DEBUG for 2xx to 4xx and at WARN for 5xx or
// an error, with the method, host, status, attempts and duration_ms. The spans and the error have the URL without its
// user information and query, the log record has no path either, and none of them a header or a body.
func TestClientDo(t *testing.T) {
	tCases := []struct {
		name         string
		method       string
		body         bodyKind
		idempotent   bool
		change       func(c *httpclient.Config)
		deadline     bool
		replies      []reply
		wantStatus   int
		wantErr      bool
		wantAttempts int
		wantMoved    bool // the last request goes to where a redirect sends it
		wantLevel    string
	}{
		{
			name:         "a successful call is sent once and logged at DEBUG",
			method:       http.MethodGet,
			idempotent:   true,
			replies:      []reply{answer(http.StatusOK)},
			wantStatus:   http.StatusOK,
			wantAttempts: 1,
			wantLevel:    "DEBUG",
		},
		{
			name:         "a redirect is followed in the same attempt",
			method:       http.MethodPost,
			body:         replayableBody,
			replies:      []reply{redirected(), answer(http.StatusOK)},
			wantStatus:   http.StatusOK,
			wantAttempts: 1,
			wantMoved:    true,
			wantLevel:    "DEBUG",
		},
		{
			name:         "a call that fails after a redirect",
			method:       http.MethodPost,
			body:         replayableBody,
			replies:      []reply{redirected(), dropped()},
			wantErr:      true,
			wantAttempts: 1,
			wantMoved:    true,
			wantLevel:    "WARN",
		},
		{
			name:         "a call past the timeout fails",
			method:       http.MethodPost,
			body:         replayableBody,
			replies:      []reply{stalled()},
			wantErr:      true,
			wantAttempts: 1,
			wantLevel:    "WARN",
		},
		{
			name:         "an idempotent call past the timeout is retried",
			method:       http.MethodGet,
			idempotent:   true,
			replies:      []reply{stalled(), answer(http.StatusOK)},
			wantStatus:   http.StatusOK,
			wantAttempts: 2,
			wantLevel:    "DEBUG",
		},
		{
			name:         "an idempotent call is retried after a network error, with its body sent again",
			method:       http.MethodPut,
			body:         replayableBody,
			idempotent:   true,
			replies:      []reply{dropped(), answer(http.StatusOK)},
			wantStatus:   http.StatusOK,
			wantAttempts: 2,
			wantLevel:    "DEBUG",
		},
		{
			name:       "an idempotent call is retried after 502, 503 and 504, at most Retries times",
			method:     http.MethodPut,
			body:       replayableBody,
			idempotent: true,
			replies: []reply{
				answer(http.StatusBadGateway),
				answer(http.StatusServiceUnavailable),
				answer(http.StatusGatewayTimeout),
				answer(http.StatusOK),
			},
			wantStatus:   http.StatusGatewayTimeout,
			wantAttempts: 3,
			wantLevel:    "WARN",
		},
		{
			name:         "an idempotent call that keeps meeting network errors fails after Retries retries",
			method:       http.MethodGet,
			idempotent:   true,
			replies:      []reply{dropped(), dropped(), dropped(), answer(http.StatusOK)},
			wantErr:      true,
			wantAttempts: 3,
			wantLevel:    "WARN",
		},
		{
			name:         "an idempotent call is sent once when no retries are configured",
			method:       http.MethodGet,
			idempotent:   true,
			change:       func(c *httpclient.Config) { c.Retries = 0 },
			replies:      []reply{answer(http.StatusServiceUnavailable)},
			wantStatus:   http.StatusServiceUnavailable,
			wantAttempts: 1,
			wantLevel:    "WARN",
		},
		{
			name:         "a non-idempotent call is not retried after a 503",
			method:       http.MethodPost,
			body:         replayableBody,
			replies:      []reply{answer(http.StatusServiceUnavailable)},
			wantStatus:   http.StatusServiceUnavailable,
			wantAttempts: 1,
			wantLevel:    "WARN",
		},
		{
			name:         "a non-idempotent call is not retried after a network error",
			method:       http.MethodPost,
			body:         replayableBody,
			replies:      []reply{dropped()},
			wantErr:      true,
			wantAttempts: 1,
			wantLevel:    "WARN",
		},
		{
			name:         "a 4xx is not retried",
			method:       http.MethodPut,
			body:         replayableBody,
			idempotent:   true,
			replies:      []reply{answer(http.StatusConflict)},
			wantStatus:   http.StatusConflict,
			wantAttempts: 1,
			wantLevel:    "DEBUG",
		},
		{
			name:         "a 429 is not retried",
			method:       http.MethodGet,
			idempotent:   true,
			replies:      []reply{answer(http.StatusTooManyRequests)},
			wantStatus:   http.StatusTooManyRequests,
			wantAttempts: 1,
			wantLevel:    "DEBUG",
		},
		{
			name:         "a 500 is not retried",
			method:       http.MethodGet,
			idempotent:   true,
			replies:      []reply{answer(http.StatusInternalServerError)},
			wantStatus:   http.StatusInternalServerError,
			wantAttempts: 1,
			wantLevel:    "WARN",
		},
		{
			name:         "an idempotent call whose body cannot be sent again is sent once",
			method:       http.MethodPut,
			body:         opaqueBody,
			idempotent:   true,
			replies:      []reply{answer(http.StatusServiceUnavailable)},
			wantStatus:   http.StatusServiceUnavailable,
			wantAttempts: 1,
			wantLevel:    "WARN",
		},
		{
			name:         "the wait before a retry stops when the request's context ends",
			method:       http.MethodGet,
			idempotent:   true,
			change:       func(c *httpclient.Config) { c.Backoff = 5 * time.Second },
			deadline:     true,
			replies:      []reply{answer(http.StatusServiceUnavailable)},
			wantStatus:   http.StatusServiceUnavailable,
			wantAttempts: 1,
			wantLevel:    "WARN",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := settingsWith(tc.change)
			f := newFixture(t, cfg, tc.replies)
			ctx := t.Context()
			if tc.deadline {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 100*time.Millisecond)
				defer cancel()
			}
			ctx, parent := f.tracerProvider.Tracer("test").Start(ctx, "caller")
			defer parent.End()
			r := f.request(t, ctx, tc.method, tc.body)
			start := time.Now()

			resp, err := f.client.Do(r, tc.idempotent)

			if took := time.Since(start); took > 2*time.Second {
				t.Errorf("Do took %v, want under 2s", took)
			}
			if resp != nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("Do error = %v, want an error %t", err, tc.wantErr)
			}
			if err != nil && resp != nil {
				t.Errorf("Do = a response and %v, want no response with an error", err)
			}
			if err == nil && resp.StatusCode != tc.wantStatus {
				t.Errorf("Do status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}

			wantPaths := slices.Repeat([]string{"/v1/charges"}, tc.wantAttempts)
			if tc.wantMoved {
				wantPaths = append(wantPaths, "/v1/moved")
			}
			requests := f.received()
			if len(requests) != len(wantPaths) {
				t.Errorf("requests the server saw = %d, want %d", len(requests), len(wantPaths))
			}
			wantBody := ""
			if tc.body != noBody {
				wantBody = bodySecret
			}
			traceID := parent.SpanContext().TraceID().String()
			for i, request := range requests {
				if request.body != wantBody {
					t.Errorf("request %d body = %q, want %q", i+1, request.body, wantBody)
				}
				if want := "token=" + querySecret; request.query != want {
					t.Errorf("request %d query = %q, want %q", i+1, request.query, want)
				}
				if !strings.Contains(request.traceparent, traceID) {
					t.Errorf("request %d traceparent = %q, want the caller's trace %s", i+1, request.traceparent, traceID)
				}
			}
			for i := 1; i < tc.wantAttempts && i < len(requests); i++ {
				minWait := cfg.Backoff << (i - 1)
				if gap := requests[i].arrived.Sub(requests[i-1].arrived); gap < minWait {
					t.Errorf("gap before attempt %d = %v, want at least %v", i+1, gap, minWait)
				}
			}

			if err != nil {
				urlErr, ok := errors.AsType[*url.Error](err)
				if want := f.server.URL + wantPaths[len(wantPaths)-1]; !ok || urlErr.URL != want {
					t.Errorf("Do error = %v, want a *url.Error of %s", err, want)
				}
			}

			spans := f.clientSpans()
			if len(spans) != len(wantPaths) {
				t.Fatalf("client spans = %d, want %d, one per request", len(spans), len(wantPaths))
			}
			for i, span := range spans {
				if got := span.SpanContext().TraceID().String(); got != traceID {
					t.Errorf("span %d trace ID = %s, want the caller's %s", i+1, got, traceID)
				}
				if got, want := urlOf(span), f.server.URL+wantPaths[i]; got != want {
					t.Errorf("span %d url.full = %q, want %q", i+1, got, want)
				}
				for _, secret := range []string{userSecret, querySecret, headerSecret, bodySecret, responseSecret} {
					if text := fmt.Sprint(span.Attributes(), span.Events(), span.Status()); strings.Contains(text, secret) {
						t.Errorf("span %d = %s, want it without %q", i+1, text, secret)
					}
				}
			}

			records := f.records(t)
			if len(records) != 1 {
				t.Fatalf("log records = %d, want 1: %s", len(records), f.logs)
			}
			record := records[0]
			host := strings.TrimPrefix(f.server.URL, "http://")
			wantAttrs := map[string]any{
				"level":    tc.wantLevel,
				"msg":      "outgoing http request",
				"method":   tc.method,
				"host":     host,
				"status":   float64(tc.wantStatus),
				"attempts": float64(tc.wantAttempts),
			}
			for key, want := range wantAttrs {
				if got := record[key]; got != want {
					t.Errorf("log attribute %s = %v, want %v", key, got, want)
				}
			}
			if duration, ok := record["duration_ms"].(float64); !ok || duration < 0 {
				t.Errorf("log attribute duration_ms = %v, want a number of milliseconds", record["duration_ms"])
			}
			for _, secret := range []string{userSecret, querySecret, headerSecret, bodySecret, responseSecret, "/v1/"} {
				if strings.Contains(f.logs.String(), secret) {
					t.Errorf("log = %s, want it without %q", f.logs, secret)
				}
			}
		})
	}
}

// New panics on a configuration LoadConfig never returns: a timeout or a backoff that is not positive, or a
// negative number of retries.
func TestNew(t *testing.T) {
	tCases := []struct {
		name      string
		change    func(c *httpclient.Config)
		wantPanic bool
	}{
		{name: "a valid configuration is taken"},
		{name: "zero retries are taken", change: func(c *httpclient.Config) { c.Retries = 0 }},
		{name: "a zero timeout panics", change: func(c *httpclient.Config) { c.Timeout = 0 }, wantPanic: true},
		{name: "a negative backoff panics", change: func(c *httpclient.Config) { c.Backoff = -time.Second }, wantPanic: true},
		{name: "a zero backoff panics", change: func(c *httpclient.Config) { c.Backoff = 0 }, wantPanic: true},
		{name: "negative retries panic", change: func(c *httpclient.Config) { c.Retries = -1 }, wantPanic: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); (recovered != nil) != tc.wantPanic {
					t.Errorf("New panic = %v, want a panic %t", recovered, tc.wantPanic)
				}
			}()

			httpclient.New(settingsWith(tc.change), slog.New(slog.DiscardHandler), tracenoop.NewTracerProvider(),
				metricnoop.NewMeterProvider(), propagation.TraceContext{})
		})
	}
}
