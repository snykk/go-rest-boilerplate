package httpserver

import (
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/rs/cors"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
)

const (
	apiCSP     = "default-src 'none'; frame-ancestors 'none'"
	swaggerCSP = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; frame-ancestors 'none'"
)

// panicKey is the key of the attribute Recover adds to an access record.
const panicKey = "panic"

// maxPathBytes is the longest path an access record keeps.
const maxPathBytes = 2048

// Middleware wraps a handler with behaviour that runs around it.
type Middleware func(http.Handler) http.Handler

// Chain wraps handler with middlewares. middlewares[0] is the outermost and sees each request first.
func Chain(handler http.Handler, middlewares ...Middleware) http.Handler {
	for _, middleware := range slices.Backward(middlewares) {
		handler = middleware(handler)
	}
	return handler
}

// RequestID keeps an incoming X-Request-ID that requestid.Valid accepts. It replaces a missing or invalid one
// with the trace ID of the request's span, so one ID finds the request in logs and traces, or with a new
// UUIDv7 when the request has no trace. Requests that continue one caller's trace without an X-Request-ID of
// their own therefore share an ID; their span IDs tell them apart. It sets the ID on the response header and on
// the context of the request passed on.
func RequestID() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := r.Header.Get(requestid.Header)
			if !requestid.Valid(requestID) {
				requestID = newRequestID(r)
			}

			w.Header().Set(requestid.Header, requestID)
			next.ServeHTTP(w, r.WithContext(requestid.With(r.Context(), requestID)))
		})
	}
}

// AccessLog writes one "http request" record after each request with method, route (the ServeMux pattern,
// or "unmatched"), path (the escaped path), status, bytes, duration_ms, client_ip (see ClientIP) and request
// (the query and the body the handler read, see RequestData), followed by the attributes added to the
// request's record (see AddLogAttrs). The path is written whatever data keeps; one longer than 2048 bytes is
// cut on a UTF-8 boundary at 2048 bytes, and …[truncated, <n> bytes] appended, n its length. A record that
// carries panic (see Recover) is logged at ERROR, whatever its status or path. Of the others, requests to the
// paths in quiet, such as health probes, are logged at DEBUG; responses with status 500 or more at ERROR, with
// status 400 or more at WARN, and the rest at INFO. A record at a level log does not enable is not built. The
// request it passes on carries the record's attributes in its context and, when data.MaxBytes is above 0, a
// body that copies what the handler reads. The route is read from that request, so the handlers between it
// and the ServeMux must pass that same request.
func AccessLog(log *slog.Logger, trusted []netip.Prefix, data RequestData, quiet ...string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			collected := &logAttrs{}
			r = r.WithContext(withLogAttrs(r.Context(), collected))
			var body *capture
			if data.MaxBytes > 0 && r.Body != nil {
				body = &capture{
					body:   r.Body,
					length: r.ContentLength,
				}
				r.Body = body
			}
			response := &recorder{ResponseWriter: w, status: http.StatusOK}

			next.ServeHTTP(response, r)

			added := collected.take()
			level := slog.LevelInfo
			switch {
			case slices.ContainsFunc(added, func(attr slog.Attr) bool { return attr.Key == panicKey }):
				level = slog.LevelError
			case slices.Contains(quiet, r.URL.Path):
				level = slog.LevelDebug
			case response.status >= http.StatusInternalServerError:
				level = slog.LevelError
			case response.status >= http.StatusBadRequest:
				level = slog.LevelWarn
			}
			if !log.Enabled(r.Context(), level) {
				return
			}

			route := r.Pattern
			if route == "" {
				route = "unmatched"
			}
			attrs := []slog.Attr{
				slog.String("method", r.Method),
				slog.String("route", route),
				slog.String("path", cut(r.URL.EscapedPath(), maxPathBytes)),
				slog.Int("status", response.status),
				slog.Int64("bytes", response.bytes),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
				slog.String("client_ip", ClientIP(r, trusted)),
			}
			if request, ok := data.attr(r, body); ok {
				attrs = append(attrs, request)
			}
			log.LogAttrs(r.Context(), level, "http request", append(attrs, added...)...)
		})
	}
}

// Recover turns a panic in a later handler into a 500 internal problem; the response never carries the panic
// value. It adds panic, the panic value, and stack, the goroutine's stack, to the request's access record
// (see AddLogAttrs), which AccessLog then writes at ERROR. Without AccessLog before it on the request's path,
// it writes them through log in a record "panic" at ERROR. It re-panics http.ErrAbortHandler, which aborts a
// response on purpose.
func Recover(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				if recovered == http.ErrAbortHandler {
					panic(recovered) // net/http expects it back: it aborts the response without logging a stack
				}

				addOrLog(r, log, "panic", nil, []slog.Attr{
					slog.Any(panicKey, recovered),
					slog.String("stack", string(debug.Stack())),
				})
				WriteProblem(w, r, Problem{
					Status: http.StatusInternalServerError,
					Code:   "internal",
					Detail: "internal server error",
				})
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders sets headers that stop browsers from sniffing, framing or loading anything the API does
// not serve. Under /swagger/ the Content-Security-Policy lets the Swagger UI load its own scripts, styles
// and images. With production set it also sends Strict-Transport-Security.
func SecurityHeaders(production bool) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := w.Header()
			header.Set("X-Content-Type-Options", "nosniff")
			header.Set("X-Frame-Options", "DENY")
			header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			header.Set("Permissions-Policy",
				"accelerometer=(), camera=(), geolocation=(), gyroscope=(), microphone=(), payment=(), usb=()")

			csp := apiCSP
			if strings.HasPrefix(r.URL.Path, "/swagger/") {
				csp = swaggerCSP
			}
			header.Set("Content-Security-Policy", csp)

			if production {
				header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}

			next.ServeHTTP(w, r)
		})
	}
}

// CORSOption adds to the headers CORS lets a browser send or read.
type CORSOption func(headers *corsHeaders)

type corsHeaders struct {
	allowed []string
	exposed []string
}

// WithAllowedHeaders lets a browser also send the named request headers, whatever their case; "*" allows every
// header.
func WithAllowedHeaders(names ...string) CORSOption {
	return func(headers *corsHeaders) {
		headers.allowed = append(headers.allowed, names...)
	}
}

// WithExposedHeaders lets a browser also read the named response headers.
func WithExposedHeaders(names ...string) CORSOption {
	return func(headers *corsHeaders) {
		headers.exposed = append(headers.exposed, names...)
	}
}

// CORS answers preflight requests and adds CORS headers for the listed origins; "*" allows every origin.
// Browsers may send Content-Type, Authorization, X-Request-ID and the W3C trace context headers (traceparent,
// tracestate and baggage), and may read X-Request-ID and Location. options add to these headers and take none
// away. Credentials are never allowed.
func CORS(origins []string, options ...CORSOption) Middleware {
	headers := corsHeaders{
		allowed: []string{"Content-Type", "Authorization", requestid.Header, "traceparent", "tracestate", "baggage"},
		exposed: []string{requestid.Header, "Location"},
	}
	for _, option := range options {
		option(&headers)
	}

	policy := cors.New(cors.Options{
		AllowedOrigins: origins,
		AllowedMethods: []string{
			http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions,
		},
		AllowedHeaders: headers.allowed,
		ExposedHeaders: headers.exposed,
		MaxAge:         600,
	})
	return policy.Handler
}

// BodyLimit caps each request body at maxBytes. Reading past the cap fails with *http.MaxBytesError, which
// DecodeJSON reports as a 413 problem.
func BodyLimit(maxBytes int64) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}

func newRequestID(r *http.Request) string {
	if spanContext := trace.SpanContextFromContext(r.Context()); spanContext.HasTraceID() {
		return spanContext.TraceID().String()
	}
	return id.New()
}

type recorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (r *recorder) WriteHeader(status int) {
	if !r.wroteHeader && status >= http.StatusOK {
		r.status, r.wroteHeader = status, true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(data []byte) (int, error) {
	r.wroteHeader = true
	written, err := r.ResponseWriter.Write(data)
	r.bytes += int64(written)
	return written, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
