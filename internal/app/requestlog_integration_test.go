//go:build integration

package app_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/app"
	"github.com/snykk/go-rest-boilerplate/internal/platform/logger"
	"github.com/snykk/go-rest-boilerplate/internal/platform/telemetry"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

// NewHandler writes one access record for a request whose store fails: at ERROR, with the problem's code,
// the request's query and body with the values of secret keys and of the LOG_REDACT_KEYS names redacted, the
// error, and an error_stack that runs from the gateway that met the error up through the use case that called
// it.
func TestNewHandlerRequestLog(t *testing.T) {
	const (
		body      = `{"slug":"hello","title":"Hello","body":"B"}`
		wantBody  = `{"slug":"hello","title":"[REDACTED]","body":"B"}`
		wantQuery = `{"token":"[REDACTED]"}`
	)
	pool := testenv.Postgres(t, migrations.FS)
	config, err := app.LoadConfig(env(map[string]string{
		"DATABASE_URL":    "postgres://unused", // the pool comes from testenv
		"REDIS_URL":       "redis://unused",    // the client comes from testenv
		"LOG_REDACT_KEYS": "title",
	}))
	if err != nil {
		t.Fatalf("LoadConfig = %v", err)
	}
	providers, err := telemetry.New(t.Context(), telemetry.Config{
		Service:     "test",
		SampleRatio: 1,
	})
	if err != nil {
		t.Fatalf("telemetry.New = %v", err)
	}
	var logs bytes.Buffer
	level := new(slog.LevelVar)
	level.Set(slog.LevelDebug)
	log, err := logger.New(&logs, logger.Options{
		Level:  level,
		Format: "json",
	})
	if err != nil {
		t.Fatalf("logger.New = %v", err)
	}
	handler := app.NewHandler(config, app.Deps{
		Log:       log,
		Level:     level,
		Pool:      pool,
		Redis:     testenv.Redis(t),
		Telemetry: providers,
	})

	if _, err := pool.Exec(t.Context(), "DROP TABLE articles"); err != nil {
		t.Fatalf("drop the articles table: %v", err)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("POST", "/v1/articles?token=t1", strings.NewReader(body)))

	if recorder.Code != 500 {
		t.Fatalf("status = %d, want 500; body %s", recorder.Code, recorder.Body)
	}
	records := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1: %s", len(records), logs.String())
	}
	var record struct {
		Level   string
		Msg     string
		Status  int
		Code    string
		Request struct {
			Query string
			Body  string
		}
		Error      string
		ErrorStack []string `json:"error_stack"`
	}
	if err := json.Unmarshal([]byte(records[0]), &record); err != nil {
		t.Fatalf("record %s is not JSON: %v", records[0], err)
	}
	if record.Level != "ERROR" || record.Msg != "http request" {
		t.Errorf("level and msg = %s %q, want ERROR %q", record.Level, record.Msg, "http request")
	}
	if record.Status != 500 || record.Code != "internal" {
		t.Errorf("status and code = %d %q, want 500 %q", record.Status, record.Code, "internal")
	}
	if record.Request.Query != wantQuery {
		t.Errorf("request.query = %s, want %s", record.Request.Query, wantQuery)
	}
	if record.Request.Body != wantBody {
		t.Errorf("request.body = %s, want %s", record.Request.Body, wantBody)
	}
	for _, value := range []string{"Hello", "t1"} {
		if strings.Contains(records[0], value) {
			t.Errorf("record = %s, want no %q in it", records[0], value)
		}
	}
	if !strings.Contains(record.Error, "insert article") {
		t.Errorf("error = %q, want it to contain %q", record.Error, "insert article")
	}
	if len(record.ErrorStack) == 0 ||
		!strings.HasPrefix(record.ErrorStack[0], "internal/modules/article/gateway/postgres/") {
		t.Errorf("error_stack = %q, want it to start in internal/modules/article/gateway/postgres/",
			record.ErrorStack)
	}
	if !slices.ContainsFunc(record.ErrorStack, func(frame string) bool {
		return strings.HasPrefix(frame, "internal/modules/article/usecase/create.go:")
	}) {
		t.Errorf("error_stack = %q, want a frame in internal/modules/article/usecase/create.go", record.ErrorStack)
	}
}
