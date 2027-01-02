// Package httpclient sends a service's outgoing HTTP calls. Each attempt has a timeout and is a client span, a
// call the caller marks idempotent is sent again with backoff after a failure that may pass, and each call is one
// log record.
//
// A provider may take a secret in a header, in the body or in the URL's query, so none of them reaches a span, a log
// record or an error. The URL's path is in the spans and the errors: a provider that takes a secret there, such as a
// webhook address that is its own password, needs a client of its own.
package httpclient

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	// drainLimit is the most bytes read from the body of a response that is retried, so that its connection can
	// be reused.
	drainLimit = 64 << 10
	// maxDelay bounds the doubled backoff, far beyond the life of any request, so that doubling never overflows.
	maxDelay = time.Duration(math.MaxInt64 / 2)
)

// Client sends HTTP requests as Do describes. It is safe for concurrent use.
type Client struct {
	client  *http.Client
	retries int
	backoff time.Duration
	log     *slog.Logger
}

// New returns a Client with cfg's timeout, retries and backoff and a connection pool of its own. Each attempt is
// a client span of tracerProvider, and its duration and sizes are recorded with meterProvider; propagator writes the
// span's trace context into the request's headers. Each call is logged through log. New panics when cfg.Timeout or
// cfg.Backoff is not positive or cfg.Retries is negative, as LoadConfig ensures.
func New(cfg Config, log *slog.Logger, tracerProvider trace.TracerProvider,
	meterProvider metric.MeterProvider, propagator propagation.TextMapPropagator) *Client {
	if cfg.Timeout <= 0 || cfg.Backoff <= 0 || cfg.Retries < 0 {
		panic("httpclient: Timeout and Backoff must be positive, and Retries 0 or more")
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &Client{
		client: &http.Client{
			Transport: otelhttp.NewTransport(spanURLTransport{next: transport},
				otelhttp.WithTracerProvider(tracerProvider),
				otelhttp.WithMeterProvider(meterProvider),
				otelhttp.WithPropagators(propagator)),
			Timeout: cfg.Timeout,
		},
		retries: cfg.Retries,
		backoff: cfg.Backoff,
		log:     log,
	}
}

// Do sends req and returns the response, as http.Client.Do does: a response of any status comes without an
// error, and the caller closes its body. Each attempt has Config.Timeout, which covers connecting, any redirects
// and reading the response's body, and is a client span named "HTTP <method>" in the trace of req's context, or one
// span for each request when it follows redirects. A span's url.full and the *url.Error of a failed call have the URL
// without its user information, query and fragment.
//
// When idempotent is true and req has no body or has GetBody, as http.NewRequest sets for an in-memory body, Do
// sends req again after an attempt that fails with an error, such as a refused connection or the timeout, or
// that answers 502, 503 or 504, at most Config.Retries times, each time with a body from GetBody. Before retry n
// it waits Config.Backoff doubled n-1 times, plus up to half as long again at random. Any other status, 429
// included, ends the call. Once req's context ends, Do sends nothing more: an attempt in flight fails, and a wait
// ends at once. A wait that ends so, or a GetBody that fails, ends the call with the last attempt's response or
// error.
//
// Each call is one "outgoing http request" log record with the attributes method, host, status (0 when Do returns
// an error), attempts and duration_ms, and error, the cause without the request's URL, when Do returns one. It is at
// DEBUG for a status under 500 and at WARN for a 5xx or an error, and never holds the request's path, query,
// headers or bodies.
func (c *Client) Do(req *http.Request, idempotent bool) (*http.Response, error) {
	start := time.Now()
	attempts := 1
	if idempotent && replayable(req) {
		attempts += c.retries
	}

	resp, err := c.client.Do(req) // #nosec G704 -- Do sends the request its caller built, to the URL the caller chose
	attempt := 1
	for ; attempt < attempts && retryable(req.Context(), resp, err); attempt++ {
		if !sleep(req.Context(), c.delay(attempt)) {
			break
		}
		again, bodyErr := resend(req)
		if bodyErr != nil {
			break
		}
		discard(resp)
		resp, err = c.client.Do(again) // #nosec G704 -- a copy of the caller's request, to the URL the caller chose
	}

	c.record(req, resp, err, attempt, time.Since(start))
	return resp, withShortURL(err)
}

// delay returns the wait before retry n, as Do describes.
func (c *Client) delay(n int) time.Duration {
	delay := min(c.backoff, maxDelay)
	for i := 1; i < n && delay <= maxDelay/2; i++ {
		delay *= 2
	}
	return delay + rand.N(delay/2+1) // #nosec G404 -- jitter spreads retries out and needs no unpredictable numbers
}

// record logs the call of req that ended with resp or err after attempts, as Do describes.
func (c *Client) record(req *http.Request, resp *http.Response, err error, attempts int, took time.Duration) {
	status := 0
	if err == nil {
		status = resp.StatusCode
	}
	level := slog.LevelDebug
	if err != nil || status >= http.StatusInternalServerError {
		level = slog.LevelWarn
	}

	attrs := []slog.Attr{
		slog.String("method", req.Method),
		slog.String("host", req.URL.Host),
		slog.Int("status", status),
		slog.Int("attempts", attempts),
		slog.Int64("duration_ms", took.Milliseconds()),
	}
	if err != nil {
		attrs = append(attrs, slog.String("error", withoutURL(err).Error()))
	}
	c.log.LogAttrs(req.Context(), level, "outgoing http request", attrs...)
}

// sleep waits for d, and reports whether ctx was still running when the wait ended.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// replayable reports whether req's body can be sent again: it has none, or GetBody gives it anew.
func replayable(req *http.Request) bool {
	return req.Body == nil || req.Body == http.NoBody || req.GetBody != nil
}

// retryable reports whether an attempt that ended with resp and err may pass when sent again: it failed while
// ctx was still running, or answered 502, 503 or 504.
func retryable(ctx context.Context, resp *http.Response, err error) bool {
	if err != nil {
		return ctx.Err() == nil
	}
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// resend returns a copy of req to send again, with a body from GetBody when req has one.
func resend(req *http.Request) (*http.Request, error) {
	again := req.Clone(req.Context())
	if req.GetBody == nil {
		return again, nil
	}
	body, err := req.GetBody()
	if err != nil {
		return nil, err
	}
	again.Body = body
	return again, nil
}

// discard reads and closes the body of resp, an attempt's response that is not returned, so that its connection
// can be reused.
func discard(resp *http.Response) {
	if resp == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, drainLimit))
	_ = resp.Body.Close()
}

// spanURLTransport sends requests through next, and shortens the URL in the span of each, which otelhttp records with
// its query.
type spanURLTransport struct {
	next http.RoundTripper
}

// RoundTrip sets the attribute url.full of the span in req's context to the URL as shortURL returns it, then sends
// req through next.
func (t spanURLTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	trace.SpanFromContext(req.Context()).SetAttributes(attribute.String("url.full", shortURL(req.URL)))
	return t.next.RoundTrip(req)
}

// shortURL returns address with its scheme, host and path only.
func shortURL(address *url.URL) string {
	short := url.URL{Scheme: address.Scheme, Host: address.Host, Path: address.Path, RawPath: address.RawPath}
	return short.String()
}

// withShortURL returns err with the URL of a *url.Error, which http.Client quotes with its query, as shortURL returns
// it, or empty when it does not parse.
func withShortURL(err error) error {
	urlErr, ok := errors.AsType[*url.Error](err)
	if !ok {
		return err
	}

	short := &url.Error{Op: urlErr.Op, Err: urlErr.Err}
	if address, parseErr := url.Parse(urlErr.URL); parseErr == nil {
		short.URL = shortURL(address)
	}
	return short
}

// withoutURL returns the cause of err without the request's URL, which a *url.Error quotes with its query.
func withoutURL(err error) error {
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		return urlErr.Err
	}
	return err
}
