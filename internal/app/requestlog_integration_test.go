//go:build integration

package app_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/contract"
)

// accessRecord is an access record as the JSON logger writes it, with the fields the tests read.
type accessRecord struct {
	Level   string
	Msg     string
	Route   string
	Path    string
	Status  int
	Code    string
	Request struct {
		Query string
		Body  string
	}
	UserID     string `json:"user_id"`
	Error      string
	ErrorStack []string `json:"error_stack"`
}

// accessRecords returns the lines of logs whose msg is "http request", decoded, in order. It fails the test when
// a line is not JSON or an access record does not decode.
func accessRecords(t *testing.T, logs string) []accessRecord {
	t.Helper()
	var records []accessRecord
	for line := range strings.Lines(logs) {
		var entry struct {
			Msg string
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %s is not JSON: %v", line, err)
		}
		if entry.Msg != "http request" {
			continue
		}

		var record accessRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("access record %s does not decode: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

// NewHandler writes one access record for a request whose store fails: at ERROR, with the problem's code, the
// signed-in user's ID, the request's query and body with the values of secret keys and of the LOG_REDACT_KEYS
// names redacted, the error, and an error_stack that runs from the gateway that met the error up through the use
// case that called it.
func TestNewHandlerRequestLog(t *testing.T) {
	const (
		body      = `{"slug":"hello","title":"Hello","body":"B"}`
		wantBody  = `{"slug":"hello","title":"[REDACTED]","body":"B"}`
		wantQuery = `{"token":"[REDACTED]"}`
	)
	f := newFixture(t)
	f.config.Platform.Log.RedactKeys = []string{"title"}
	f.handler = newHandler(t, f.config, f.deps)
	editorID := f.provision(t, "editor@example.com", "editor-password", contract.RoleReader, contract.RoleEditor)
	editor := f.signIn(t, "editor@example.com", "editor-password").access

	if _, err := f.deps.Pool.Exec(t.Context(), "DROP TABLE articles"); err != nil {
		t.Fatalf("drop the articles table: %v", err)
	}
	f.logs.Reset()

	recorder := f.do("POST", "/v1/articles?token=t1", body, editor)

	wantStatus(t, recorder, 500, "create with the articles table dropped")
	records := accessRecords(t, f.logs.String())
	if len(records) != 1 {
		t.Fatalf("access records = %d, want 1: %s", len(records), f.logs)
	}
	record := records[0]
	if record.Level != "ERROR" {
		t.Errorf("level = %s, want ERROR", record.Level)
	}
	if record.Request.Body != wantBody {
		t.Errorf("request.body = %s, want %s", record.Request.Body, wantBody)
	}
	if record.Request.Query != wantQuery {
		t.Errorf("request.query = %s, want %s", record.Request.Query, wantQuery)
	}
	if record.UserID != editorID {
		t.Errorf("user_id = %q, want the editor's %q", record.UserID, editorID)
	}
	if record.Status != 500 || record.Code != "internal" {
		t.Errorf("status and code = %d %q, want 500 %q", record.Status, record.Code, "internal")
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
	line := logRecord(f.logs.String(), `"msg":"http request"`)
	for _, value := range []string{"Hello", "t1"} {
		if strings.Contains(line, value) {
			t.Errorf("record = %s, want no %q in it", line, value)
		}
	}
}
