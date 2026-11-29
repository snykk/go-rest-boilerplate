package httpserver_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/logger"
)

var errStoreDown = errors.New("store down")

// background is what a handler in TestAddLogAttrs has beyond its request: goroutines, which the test waits
// for after ServeHTTP returned, and served, which the test closes once ServeHTTP returned.
type background struct {
	goroutines *sync.WaitGroup
	served     <-chan struct{}
}

// AddLogAttrs adds attributes to the access record of the request, from its handler or from a goroutine the
// handler waits for. A later attribute replaces an earlier one with its key, and one with a key the access
// record writes itself, or the application's logger adds to every record, is dropped, also inside a group with
// an empty key, whose members count one by one. An attribute added after the record was written is lost,
// without a race or a panic, and without an access log the call does nothing.
func TestAddLogAttrs(t *testing.T) {
	tCases := []struct {
		name      string
		accessLog bool
		handle    func(w http.ResponseWriter, r *http.Request, bg background)
		want      map[string]any // attributes of the access record
		wantOnce  []string       // keys the access record writes once
	}{
		{
			name:      "an attribute the handler adds is in the record",
			accessLog: true,
			handle: func(w http.ResponseWriter, r *http.Request, _ background) {
				httpserver.AddLogAttrs(r.Context(), slog.String("order_id", "o-1"))
			},
			want: map[string]any{"order_id": "o-1"},
		},
		{
			name:      "a later attribute replaces an earlier one with its key",
			accessLog: true,
			handle: func(w http.ResponseWriter, r *http.Request, _ background) {
				httpserver.AddLogAttrs(r.Context(), slog.String("order_id", "o-1"))
				httpserver.AddLogAttrs(r.Context(), slog.String("order_id", "o-2"))
			},
			want:     map[string]any{"order_id": "o-2"},
			wantOnce: []string{"order_id"},
		},
		{
			name:      "an attribute with a key the access record writes is dropped",
			accessLog: true,
			handle: func(w http.ResponseWriter, r *http.Request, _ background) {
				httpserver.AddLogAttrs(r.Context(), slog.Int("status", 299))
				w.WriteHeader(201)
			},
			want:     map[string]any{"status": float64(201)},
			wantOnce: []string{"status"},
		},
		{
			name:      "an attribute with a key the application's logger adds to every record is dropped",
			accessLog: true,
			handle: func(w http.ResponseWriter, r *http.Request, _ background) {
				httpserver.AddLogAttrs(r.Context(),
					slog.String("service", "billing"), slog.String("version", "2"), slog.String("env", "staging"))
			},
			want: map[string]any{
				"service": "orders",
				"version": "v1.2.3",
				"env":     "production",
			},
			wantOnce: []string{"service", "version", "env"},
		},
		{
			name:      "the members of a group with an empty key are dropped or replaced one by one",
			accessLog: true,
			handle: func(w http.ResponseWriter, r *http.Request, _ background) {
				httpserver.AddLogAttrs(r.Context(),
					slog.Group("", slog.Int("status", 1), slog.String("order_id", "o-1")))
				httpserver.AddLogAttrs(r.Context(), slog.String("order_id", "o-2"))
				w.WriteHeader(201)
			},
			want: map[string]any{
				"status":   float64(201),
				"order_id": "o-2",
			},
			wantOnce: []string{"status", "order_id"},
		},
		{
			name:      "an attribute added from a goroutine before the handler returns is in the record",
			accessLog: true,
			handle: func(w http.ResponseWriter, r *http.Request, bg background) {
				bg.goroutines.Go(func() {
					httpserver.AddLogAttrs(r.Context(), slog.String("order_id", "o-1"))
				})
				bg.goroutines.Wait()
			},
			want: map[string]any{"order_id": "o-1"},
		},
		{
			name:      "an attribute added after the record was written is lost",
			accessLog: true,
			handle: func(w http.ResponseWriter, r *http.Request, bg background) {
				ctx := r.Context()
				httpserver.AddLogAttrs(ctx, slog.String("order_id", "o-1"))
				bg.goroutines.Go(func() {
					<-bg.served
					httpserver.AddLogAttrs(ctx, slog.String("order_id", "o-2"))
				})
			},
			want: map[string]any{"order_id": "o-1"},
		},
		{
			name: "without an access log the call does nothing",
			handle: func(w http.ResponseWriter, r *http.Request, _ background) {
				httpserver.AddLogAttrs(r.Context(), slog.String("order_id", "o-1"))
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			var goroutines sync.WaitGroup
			served := make(chan struct{})
			var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				tc.handle(w, r, background{
					goroutines: &goroutines,
					served:     served,
				})
			})
			if tc.accessLog {
				log, err := logger.New(&logs, logger.Options{
					Level:  slog.LevelDebug,
					Format: "json",
					Attrs: []slog.Attr{
						slog.String("service", "orders"),
						slog.String("version", "v1.2.3"),
						slog.String("env", "production"),
					},
				})
				if err != nil {
					t.Fatalf("logger.New = %v", err)
				}
				handler = httpserver.AccessLog(log, nil, httpserver.RequestData{})(handler)
			}

			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/orders", nil))
			close(served)
			goroutines.Wait()

			if !tc.accessLog {
				if logs.Len() != 0 {
					t.Errorf("log = %s, want no record", logs.String())
				}
				return
			}
			wantAttrs(t, logRecord(t, &logs), tc.want)
			for _, key := range tc.wantOnce {
				if n := strings.Count(logs.String(), `"`+key+`":`); n != 1 {
					t.Errorf("%s written %d times, want once; log %s", key, n, logs.String())
				}
			}
		})
	}
}

// RecordError adds the error's text to the request's access record and, without an access log, writes it in a
// "request failed" record at ERROR instead. An error whose frames all lie in this package, which
// errstack.Frames drops, gets no error_stack, and replaces an earlier error together with its error_stack.
func TestRecordError(t *testing.T) {
	tCases := []struct {
		name      string
		accessLog bool
		earlier   []slog.Attr // added before RecordError, as an earlier call with an error with frames would
		err       error
		want      map[string]any // attributes of the one record
	}{
		{
			name:      "an error inside an access log is in the request's record",
			accessLog: true,
			err:       errStoreDown,
			want: map[string]any{
				"msg":    "http request",
				"level":  "ERROR",
				"status": float64(500),
				"error":  "store down",
			},
		},
		{
			name:      "an error wrapped in this package gets no error_stack",
			accessLog: true,
			err:       errstack.Wrap(errStoreDown, "insert order"),
			want: map[string]any{
				"msg":   "http request",
				"level": "ERROR",
				"error": "insert order: store down",
			},
		},
		{
			name:      "an error without frames removes the error_stack of an earlier error",
			accessLog: true,
			earlier: []slog.Attr{
				slog.String("error", "insert order: connection refused"),
				slog.Any("error_stack", []string{"internal/modules/order/gateway/postgres/insert.go:12"}),
			},
			err: errStoreDown,
			want: map[string]any{
				"msg":   "http request",
				"level": "ERROR",
				"error": "store down",
			},
		},
		{
			name: "without an access log the error gets a record of its own",
			err:  errStoreDown,
			want: map[string]any{
				"msg":   "request failed",
				"level": "ERROR",
				"error": "store down",
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			log := newJSONLogger(t, &logs)
			var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				httpserver.AddLogAttrs(r.Context(), tc.earlier...)
				httpserver.RecordError(r, log, tc.err)
				w.WriteHeader(500)
			})
			if tc.accessLog {
				handler = httpserver.AccessLog(log, nil, httpserver.RequestData{})(handler)
			}

			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/orders", nil))

			record := logRecord(t, &logs)
			wantAttrs(t, record, tc.want)
			if stack, ok := record["error_stack"]; ok {
				t.Errorf("error_stack = %v, want none", stack)
			}
		})
	}
}
