//go:build integration

package ratelimit_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	goredis "github.com/redis/go-redis/v9"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

// group is the name of the test's limit.
const group = "checkout"

// fixture is a test's Redis and a handler behind the limit under test, with the logs and metrics of the limit.
type fixture struct {
	client  *goredis.Client
	logs    *bytes.Buffer
	metrics *sdkmetric.ManualReader
	handler http.Handler
	served  int
}

// newFixture returns a fixture whose handler answers 204 behind limit, keyed by the client's address.
func newFixture(t *testing.T, limit ratelimit.Limit) *fixture {
	f := &fixture{
		client:  testenv.Redis(t),
		logs:    &bytes.Buffer{},
		metrics: sdkmetric.NewManualReader(),
	}
	limited := ratelimit.Middleware(f.client, group, limit, ratelimit.ByIP(nil),
		slog.New(slog.NewJSONHandler(f.logs, nil)), sdkmetric.NewMeterProvider(sdkmetric.WithReader(f.metrics)))
	f.handler = limited(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.served++
		w.WriteHeader(http.StatusNoContent)
	}))
	return f
}

// send sends a request from the client at address and returns the response.
func (f *fixture) send(address string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/v1/checkout", nil)
	r.RemoteAddr = address + ":51000"
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, r)
	return recorder
}

// counted returns the value of the counter name for the test's group. It fails the test when a value carries
// another group.
func (f *fixture) counted(t *testing.T, name string) int64 {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := f.metrics.Collect(t.Context(), &data); err != nil {
		t.Fatalf("Collect = %v", err)
	}

	var total int64
	for _, scope := range data.ScopeMetrics {
		for _, recorded := range scope.Metrics {
			sum, ok := recorded.Data.(metricdata.Sum[int64])
			if !ok || recorded.Name != name {
				continue
			}
			for _, point := range sum.DataPoints {
				if value, _ := point.Attributes.Value("group"); value.AsString() != group {
					t.Errorf("%s attribute group = %q, want %q", name, value.AsString(), group)
				}
				total += point.Value
			}
		}
	}
	return total
}

// warnings returns the limit's WARN records, each with its attributes as JSON values.
func (f *fixture) warnings(t *testing.T) []map[string]any {
	t.Helper()
	var found []map[string]any
	for line := range strings.Lines(f.logs.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		if record["level"] == "WARN" {
			found = append(found, record)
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
