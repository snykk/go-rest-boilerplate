//go:build integration

package idempotency_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/idempotency"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const (
	checkout     = "/v1/checkout"
	payment7     = "/v1/orders/7/payment"
	payment8     = "/v1/orders/8/payment"
	callerHeader = "X-Test-Caller"
	largeBody    = 1<<20 + 1
	shortLockTTL = 50 * time.Millisecond
)

// settings returns the usual configuration of the middleware under test.
func settings() idempotency.Config {
	return idempotency.Config{
		TTL:     time.Hour,
		LockTTL: 30 * time.Second,
	}
}

// answer is how the test's handler answers every request: with status and, when large is set, a body one byte
// over 1 MiB, else a JSON body naming the run and echoing the request's body. With block set its first run
// waits until the fixture unblocks it; with closeDuring set each run closes the middleware's Redis client
// before it answers; with disconnect set each run ends the request's context, as a client that has gone does,
// before it answers; with panics set each run panics instead of answering. With outlive set the first run
// outlives its lock: it waits for twice the lock TTL before it answers, and with retake also set, it then sends
// its request again, which runs as the second run, before it answers.
type answer struct {
	status      int
	large       bool
	block       bool
	closeDuring bool
	disconnect  bool
	panics      bool
	outlive     bool
	retake      bool
}

// disconnectKey is the context key of the function that ends a request's context, as its client going does.
type disconnectKey struct{}

// request is a POST a case sends: by caller, unless empty, to path, with the Idempotency-Key key, unless empty,
// and body.
type request struct {
	caller string
	path   string
	key    string
	body   string
}

// state is what Redis holds once a case's requests are answered.
type state int

const (
	// stateEmpty is no key at all.
	stateEmpty state = iota
	// stateKept is the record of the case's first request, kept for longer than the lock TTL.
	stateKept
	// stateLocked is the record of the case's first request, kept for the lock TTL at most.
	stateLocked
)

// fixture is a test's Redis and a router whose routes run the handler behind the middleware under test, with
// the middleware's logs and metrics. The test inspects Redis through inspector, which stays open when the
// middleware's client is closed.
type fixture struct {
	client    *goredis.Client
	inspector *goredis.Client
	cfg       idempotency.Config
	answer    answer
	logs      *bytes.Buffer
	metrics   *sdkmetric.ManualReader
	server    http.Handler
	runs      atomic.Int64
	started   chan struct{}
	release   chan struct{}
	unblock   func()
}

// newFixture returns a fixture whose handler answers as a does, on the routes POST /v1/checkout and
// POST /v1/orders/{id}/payment, behind httpserver.Recover and the middleware configured with cfg.
func newFixture(t *testing.T, a answer, cfg idempotency.Config) *fixture {
	client := testenv.Redis(t)
	inspector := goredis.NewClient(&goredis.Options{
		Addr: client.Options().Addr,
		DB:   client.Options().DB,
	})
	t.Cleanup(func() { _ = inspector.Close() })
	f := &fixture{
		client:    client,
		inspector: inspector,
		cfg:       cfg,
		answer:    a,
		logs:      &bytes.Buffer{},
		metrics:   sdkmetric.NewManualReader(),
		started:   make(chan struct{}),
		release:   make(chan struct{}),
	}
	f.unblock = sync.OnceFunc(func() { close(f.release) })
	t.Cleanup(f.unblock)

	log := slog.New(slog.NewJSONHandler(f.logs, nil))
	router := httpserver.NewRouter()
	routes := router.Group("/v1", asCaller, idempotency.Middleware(client, cfg, log,
		sdkmetric.NewMeterProvider(sdkmetric.WithReader(f.metrics))))
	routes.Handle(http.MethodPost, "/checkout", http.HandlerFunc(f.handle))
	routes.Handle(http.MethodPost, "/orders/{id}/payment", http.HandlerFunc(f.handle))
	f.server = httpserver.Recover(log)(router.Handler())
	return f
}

// asCaller passes a request on with the principal its X-Test-Caller header names, and without a principal when
// the header is empty.
func asCaller(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if caller := r.Header.Get(callerHeader); caller != "" {
			r = r.WithContext(auth.WithPrincipal(r.Context(), auth.Principal{ID: caller}))
		}
		next.ServeHTTP(w, r)
	})
}

// handle is the test's handler: it counts its runs and answers as the fixture's answer says, with the headers
// Content-Type and Location.
func (f *fixture) handle(w http.ResponseWriter, r *http.Request) {
	run := f.runs.Add(1)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusTeapot)
		return
	}
	if f.answer.block && run == 1 {
		close(f.started)
		<-f.release
	}
	if f.answer.outlive && run == 1 {
		time.Sleep(2 * f.cfg.LockTTL)
		if f.answer.retake {
			f.send(requestOf(r, body))
		}
	}
	if f.answer.closeDuring {
		_ = f.client.Close()
	}
	if f.answer.disconnect {
		r.Context().Value(disconnectKey{}).(context.CancelFunc)()
	}
	if f.answer.panics {
		panic("handler failed")
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Location", fmt.Sprintf("/v1/orders/%d", run))
	w.WriteHeader(f.answer.status)
	if f.answer.large {
		_, _ = w.Write(bytes.Repeat([]byte("a"), largeBody))
		return
	}
	_, _ = fmt.Fprintf(w, `{"run":%d,"echo":%q}`, run, body)
}

// send sends req and returns the response. The request's context carries the function that ends it.
func (f *fixture) send(req request) *httptest.ResponseRecorder {
	ctx, disconnect := context.WithCancel(context.Background())
	defer disconnect()
	ctx = context.WithValue(ctx, disconnectKey{}, disconnect)
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, req.path, strings.NewReader(req.body))
	r.Header.Set("Content-Type", "application/json")
	if req.caller != "" {
		r.Header.Set(callerHeader, req.caller)
	}
	if req.key != "" {
		r.Header.Set("Idempotency-Key", req.key)
	}
	recorder := httptest.NewRecorder()
	f.server.ServeHTTP(recorder, r)
	return recorder
}

// requestOf returns the request r, whose body was body, as send sends it.
func requestOf(r *http.Request, body []byte) request {
	return request{
		caller: r.Header.Get(callerHeader),
		path:   r.URL.Path,
		key:    r.Header.Get("Idempotency-Key"),
		body:   string(body),
	}
}

// sendAll sends requests in order and returns their responses. With the answer's block set, the first request
// runs on its own while the others are sent, and is unblocked once they are answered.
func (f *fixture) sendAll(t *testing.T, requests []request) []*httptest.ResponseRecorder {
	t.Helper()
	responses := make([]*httptest.ResponseRecorder, len(requests))
	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		responses[0] = f.send(requests[0])
	}()
	if f.answer.block {
		select {
		case <-f.started:
		case <-time.After(10 * time.Second):
			t.Fatal("the first request did not reach the handler within 10s")
		}
	} else {
		<-firstDone
	}

	for n := 1; n < len(requests); n++ {
		responses[n] = f.send(requests[n])
	}
	f.unblock()
	<-firstDone
	return responses
}

// checkState fails the test when Redis does not hold want once the case's requests, the first of them first,
// are answered.
func (f *fixture) checkState(t *testing.T, want state, first request) {
	t.Helper()
	if want == stateEmpty {
		if size, err := f.inspector.DBSize(t.Context()).Result(); err != nil || size != 0 {
			t.Errorf("DBSize = %d, %v; want 0", size, err)
		}
		return
	}

	key := recordKey(first)
	ttl, err := f.inspector.PTTL(t.Context(), key).Result()
	if err != nil {
		t.Fatalf("PTTL(%q) = %v", key, err)
	}
	low, high := f.cfg.LockTTL, f.cfg.TTL
	if want == stateLocked {
		low, high = 0, f.cfg.LockTTL
	}
	if ttl <= low || ttl > high {
		t.Errorf("PTTL(%q) = %v, want more than %v and at most %v", key, ttl, low, high)
	}
}

// recordKey returns the Redis key of the record of req: its caller, route pattern and the SHA-256 of its key.
func recordKey(req request) string {
	route := req.path
	if strings.HasPrefix(req.path, "/v1/orders/") {
		route = "/v1/orders/{id}/payment"
	}
	sum := sha256.Sum256([]byte(req.key))
	return "idempotency:" + req.caller + ":" + http.MethodPost + " " + route + ":" + hex.EncodeToString(sum[:])
}

// replays returns the value of idempotency_replays_total.
func (f *fixture) replays(t *testing.T) int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := f.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatalf("Collect = %v", err)
	}

	var total int64
	for _, scope := range data.ScopeMetrics {
		for _, recorded := range scope.Metrics {
			if sum, ok := recorded.Data.(metricdata.Sum[int64]); ok && recorded.Name == "idempotency_replays_total" {
				for _, point := range sum.DataPoints {
					total += point.Value
				}
			}
		}
	}
	return total
}

// warnings returns the messages of the middleware's WARN records.
func (f *fixture) warnings(t *testing.T) []string {
	t.Helper()
	var found []string
	for line := range strings.Lines(f.logs.String()) {
		var record struct {
			Level string `json:"level"`
			Msg   string `json:"msg"`
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		if record.Level == "WARN" {
			found = append(found, record.Msg)
		}
	}
	return found
}

// problemCode returns the code member of the problem in recorder's body.
func problemCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("body %q is not a problem: %v", recorder.Body, err)
	}
	return problem.Code
}
