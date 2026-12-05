package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"sync"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// AddLogAttrs adds attrs to the access record of the request whose context ctx derives from (see AccessLog).
// The members of a group with an empty key are added one by one, as slog inlines them. An attribute replaces
// an earlier one with the same key. An attribute with a key the access record writes itself (method, route,
// path, status, bytes, duration_ms, client_ip, request), the logger adds (time, level, msg, source,
// request_id, trace_id, span_id) or the application's logger adds to every record (service, version, env) is
// dropped. Without AccessLog before it on the request's path, AddLogAttrs does nothing. It is safe for
// concurrent use, also after the record was written, when the attributes are lost.
func AddLogAttrs(ctx context.Context, attrs ...slog.Attr) {
	if collected, ok := logAttrsFrom(ctx); ok {
		collected.add(attrs)
	}
}

// RecordError adds error, err's text, and error_stack, the frames errstack.Frames reports for err when there
// are any, to the access record of r (see AddLogAttrs). The two replace an earlier error and error_stack
// together, so an error without frames leaves the record no error_stack. Without AccessLog before it on r's
// path, it writes them through log in a record "request failed" at ERROR. err must not be nil.
func RecordError(r *http.Request, log *slog.Logger, err error) {
	attrs := []slog.Attr{slog.String("error", err.Error())}
	if frames := errstack.Frames(err); frames != nil {
		attrs = append(attrs, slog.Any("error_stack", frames))
	}
	addOrLog(r, log, "request failed", []string{"error", "error_stack"}, attrs)
}

// addOrLog removes the attributes with the keys in replaced from the access record of r and adds attrs, in
// one step. Without AccessLog before it on r's path, it writes attrs through log in a record message at
// ERROR.
func addOrLog(r *http.Request, log *slog.Logger, message string, replaced []string, attrs []slog.Attr) {
	collected, ok := logAttrsFrom(r.Context())
	if !ok {
		log.LogAttrs(r.Context(), slog.LevelError, message, attrs...)
		return
	}
	collected.replace(replaced, attrs)
}

type logAttrsKey struct{}

// logAttrs collects the attributes added to one request's access record.
type logAttrs struct {
	mu     sync.Mutex
	attrs  []slog.Attr
	sealed bool
}

func withLogAttrs(ctx context.Context, attrs *logAttrs) context.Context {
	return context.WithValue(ctx, logAttrsKey{}, attrs)
}

func logAttrsFrom(ctx context.Context) (*logAttrs, bool) {
	attrs, ok := ctx.Value(logAttrsKey{}).(*logAttrs)
	return attrs, ok
}

// add adds attrs as replace does, removing nothing.
func (a *logAttrs) add(attrs []slog.Attr) {
	a.replace(nil, attrs)
}

// replace removes the attributes with the keys in replaced, then adds attrs: the members of a group with an
// empty key one by one, each replacing an attribute with the same key, and none with a reserved key. It does
// nothing once take was called.
func (a *logAttrs) replace(replaced []string, attrs []slog.Attr) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.sealed {
		return
	}
	a.attrs = slices.DeleteFunc(a.attrs, func(added slog.Attr) bool {
		return slices.Contains(replaced, added.Key)
	})
	a.put(attrs)
}

// put adds attrs as replace does; a.mu must be held.
func (a *logAttrs) put(attrs []slog.Attr) {
	for _, attr := range attrs {
		if attr.Key == "" && attr.Value.Kind() == slog.KindGroup {
			a.put(attr.Value.Group())
			continue
		}
		if reservedLogKey(attr.Key) {
			continue
		}
		i := slices.IndexFunc(a.attrs, func(added slog.Attr) bool { return added.Key == attr.Key })
		if i < 0 {
			a.attrs = append(a.attrs, attr)
			continue
		}
		a.attrs[i] = attr
	}
}

// take returns the collected attributes and makes later calls to add do nothing.
func (a *logAttrs) take() []slog.Attr {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.sealed = true
	return a.attrs
}

// reservedLogKey reports whether the access record, the logger or the application's logger writes an
// attribute with key itself.
func reservedLogKey(key string) bool {
	switch key {
	case "method", "route", "path", "status", "bytes", "duration_ms", "client_ip", "request",
		slog.TimeKey, slog.LevelKey, slog.MessageKey, slog.SourceKey, "request_id", "trace_id", "span_id",
		"service", "version", "env":
		return true
	}
	return false
}
