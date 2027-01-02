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
	RequestID  string   `json:"request_id"`
}

// handlerRecord is an "event handler failed" record as the JSON logger writes it, with the fields the tests
// read.
type handlerRecord struct {
	Level      string
	Msg        string
	Handler    string
	Error      string
	ErrorStack []string `json:"error_stack"`
	RequestID  string   `json:"request_id"`
}

// accessRecords returns the lines of logs whose msg is "http request", decoded, in order. It fails the test when
// a line is not JSON or an access record does not decode.
func accessRecords(t *testing.T, logs string) []accessRecord {
	t.Helper()
	return decodeRecords[accessRecord](t, logs, "http request")
}

// decodeRecords returns the lines of logs whose msg is msg, each decoded into an R, in order. It fails the test
// when a line is not JSON or one of those lines does not decode into an R.
func decodeRecords[R any](t *testing.T, logs, msg string) []R {
	t.Helper()
	var records []R
	for line := range strings.Lines(logs) {
		var entry struct {
			Msg string
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %s is not JSON: %v", line, err)
		}
		if entry.Msg != msg {
			continue
		}

		var record R
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("%s record %s does not decode: %v", msg, line, err)
		}
		records = append(records, record)
	}
	return records
}

// NewService writes one log record, the access record, for a request whose store fails: at ERROR, with the
// problem's code, the signed-in user's ID when there is one, the request's query and body with the values of
// secret keys and of the LOG_REDACT_KEYS names redacted, the error, and an error_stack that runs from the gateway
// that met the error up through the use case that called it. No module writes a failure record of its own.
func TestNewServiceRequestLog(t *testing.T) {
	tCases := []struct {
		name string
		// prepare signs in the request's caller and stores what the request needs. It returns the caller's user
		// ID and access token, "" for no caller, and the request's body.
		prepare    func(t *testing.T, f *fixture) (userID, token, body string)
		breakStore string // the statement that makes the store fail
		target     string
		wantBody   string // "" means the body as sent
		wantQuery  string
		wantError  string   // text the error holds
		wantStack  string   // the prefix of the first frame of error_stack
		wantFrame  string   // the prefix of a frame error_stack holds
		secrets    []string // values the record must not hold
	}{
		{
			name: "an article the store cannot create",
			prepare: func(t *testing.T, f *fixture) (string, string, string) {
				editorID := f.provision(t, "editor@example.com", "editor-password",
					contract.RoleReader, contract.RoleEditor)
				editor := f.signIn(t, "editor@example.com", "editor-password").access
				return editorID, editor, `{"slug":"hello","title":"Hello","body":"B"}`
			},
			breakStore: "DROP TABLE articles",
			target:     "/v1/articles?token=t1",
			wantBody:   `{"slug":"hello","title":"[REDACTED]","body":"B"}`,
			wantQuery:  `{"token":"[REDACTED]"}`,
			wantError:  "insert article",
			wantStack:  "internal/modules/article/gateway/postgres/",
			wantFrame:  "internal/modules/article/usecase/create.go:",
			secrets:    []string{"Hello", "t1"},
		},
		{
			name: "a sign-in whose user the store cannot read",
			prepare: func(*testing.T, *fixture) (string, string, string) {
				return "", "", `{"email":"x@example.com","password":"p4ssword-1"}`
			},
			breakStore: "DROP TABLE users CASCADE",
			target:     "/v1/auth/login",
			wantBody:   `{"email":"x@example.com","password":"[REDACTED]"}`,
			wantError:  "select user by email",
			wantStack:  "internal/modules/identity/gateway/postgres/",
			wantFrame:  "internal/modules/identity/usecase/login.go:",
			secrets:    []string{"p4ssword-1"},
		},
		{
			name: "a reader's comment the store cannot create, on a published article",
			prepare: func(t *testing.T, f *fixture) (string, string, string) {
				f.provision(t, "editor@example.com", "editor-password",
					contract.RoleReader, contract.RoleEditor)
				editor := f.signIn(t, "editor@example.com", "editor-password").access
				articleID := f.publish(t, editor, "hello")
				readerID := f.provision(t, "reader@example.com", "reader-password", contract.RoleReader)
				reader := f.signIn(t, "reader@example.com", "reader-password").access
				return readerID, reader, commentBody(articleID, "Nice one.")
			},
			breakStore: "DROP TABLE comments",
			target:     "/v1/comments",
			wantError:  "insert comment",
			wantStack:  "internal/modules/comment/gateway/postgres/",
			wantFrame:  "internal/modules/comment/usecase/add.go:",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.config.Platform.Log.RedactKeys = []string{"title"}
			f.handler = newService(t, f.config, f.deps).Handler()
			userID, token, body := tc.prepare(t, f)
			wantBody := tc.wantBody
			if wantBody == "" {
				wantBody = body
			}

			if _, err := f.deps.Pool.Exec(t.Context(), tc.breakStore); err != nil {
				t.Fatalf("%s = %v", tc.breakStore, err)
			}

			f.logs.Reset()
			recorder := f.do("POST", tc.target, body, token)

			wantStatus(t, recorder, 500, "POST "+tc.target+" with the store broken")
			lines := slices.Collect(strings.Lines(f.logs.String()))
			if len(lines) != 1 {
				t.Fatalf("log lines = %d, want 1: %s", len(lines), f.logs)
			}
			records := accessRecords(t, lines[0])
			if len(records) != 1 {
				t.Fatalf("access records = %d, want 1: %s", len(records), lines[0])
			}
			record := records[0]
			if record.Level != "ERROR" {
				t.Errorf("level = %s, want ERROR", record.Level)
			}
			if record.Request.Body != wantBody {
				t.Errorf("request.body = %s, want %s", record.Request.Body, wantBody)
			}
			if record.Request.Query != tc.wantQuery {
				t.Errorf("request.query = %s, want %s", record.Request.Query, tc.wantQuery)
			}
			if record.UserID != userID {
				t.Errorf("user_id = %q, want %q", record.UserID, userID)
			}
			if record.Status != 500 || record.Code != "internal" {
				t.Errorf("status and code = %d %q, want 500 %q", record.Status, record.Code, "internal")
			}
			if !strings.Contains(record.Error, tc.wantError) {
				t.Errorf("error = %q, want it to contain %q", record.Error, tc.wantError)
			}
			if len(record.ErrorStack) == 0 || !strings.HasPrefix(record.ErrorStack[0], tc.wantStack) {
				t.Errorf("error_stack = %q, want it to start in %s", record.ErrorStack, tc.wantStack)
			}
			if !slices.ContainsFunc(record.ErrorStack, func(frame string) bool {
				return strings.HasPrefix(frame, tc.wantFrame)
			}) {
				t.Errorf("error_stack = %q, want a frame in %s", record.ErrorStack, tc.wantFrame)
			}
			for _, secret := range tc.secrets {
				if strings.Contains(lines[0], secret) {
					t.Errorf("record = %s, want no %q in it", lines[0], secret)
				}
			}
		})
	}
}

// NewService serves an article's deletion during which the comment module's ArticleDeleted handler fails: the
// bus logs the failure with its stack and the deleting request's request_id, and the request still answers 204.
func TestNewServiceEventHandlerRecord(t *testing.T) {
	f := newFixture(t)
	f.provision(t, "editor@example.com", "editor-password", contract.RoleReader, contract.RoleEditor)
	editor := f.signIn(t, "editor@example.com", "editor-password").access
	articleID := f.publish(t, editor, "hello")

	if _, err := f.deps.Pool.Exec(t.Context(), "DROP TABLE comments"); err != nil {
		t.Fatalf("DROP TABLE comments = %v", err)
	}

	f.logs.Reset()
	recorder := f.do("DELETE", "/v1/articles/"+articleID, "", editor)

	wantStatus(t, recorder, 204, "DELETE /v1/articles/"+articleID+" with the comments table dropped")
	logs := f.logs.String()
	if lines := slices.Collect(strings.Lines(logs)); len(lines) != 2 {
		t.Fatalf("log lines = %d, want 2: %s", len(lines), logs)
	}

	records := accessRecords(t, logs)
	if len(records) != 1 {
		t.Fatalf("access records = %d, want 1: %s", len(records), logs)
	}
	record := records[0]
	if record.Status != 204 || record.Error != "" {
		t.Errorf("status and error = %d %q, want 204 and none", record.Status, record.Error)
	}
	if record.RequestID == "" {
		t.Errorf("request_id = %q, want one", record.RequestID)
	}

	failures := decodeRecords[handlerRecord](t, logs, "event handler failed")
	if len(failures) != 1 {
		t.Fatalf("event handler failed records = %d, want 1: %s", len(failures), logs)
	}
	failure := failures[0]
	if failure.Level != "ERROR" {
		t.Errorf("level = %s, want ERROR", failure.Level)
	}
	if failure.Handler != "comment.article-deleted" {
		t.Errorf("handler = %q, want %q", failure.Handler, "comment.article-deleted")
	}
	wantError := "delete the comments of article " + articleID
	if !strings.Contains(failure.Error, wantError) {
		t.Errorf("error = %q, want it to contain %q", failure.Error, wantError)
	}
	wantFirst := "internal/modules/comment/gateway/postgres/delete_for_article.go:"
	if len(failure.ErrorStack) == 0 || !strings.HasPrefix(failure.ErrorStack[0], wantFirst) {
		t.Errorf("error_stack = %q, want its first frame to start with %q", failure.ErrorStack, wantFirst)
	}
	wantThrough := "internal/modules/comment/transport/event/article_deleted.go:"
	if !slices.ContainsFunc(failure.ErrorStack, func(frame string) bool {
		return strings.HasPrefix(frame, wantThrough)
	}) {
		t.Errorf("error_stack = %q, want a frame starting with %q", failure.ErrorStack, wantThrough)
	}
	if failure.RequestID != record.RequestID {
		t.Errorf("request_id = %q, want the access record's %q", failure.RequestID, record.RequestID)
	}
}
