package httpserver_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// WriteProblem writes an RFC 9457 problem carrying the request ID of the request's context, and adds the
// problem's code to the request's access record.
func TestWriteProblem(t *testing.T) {
	var logs bytes.Buffer
	handler := httpserver.AccessLog(newJSONLogger(t, &logs), nil, httpserver.RequestData{})(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			httpserver.WriteProblem(w, r, httpserver.Problem{
				Status: 409,
				Code:   "slug_taken",
				Detail: "the slug is taken",
			})
		}))
	request := httptest.NewRequest("POST", "/v1/articles", nil)
	request = request.WithContext(requestid.With(request.Context(), "rid-1"))
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != 409 {
		t.Errorf("status = %d, want 409", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", contentType)
	}
	var got map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q is not JSON: %v", recorder.Body, err)
	}
	want := map[string]any{
		"type":       "about:blank",
		"title":      "Conflict",
		"status":     float64(409),
		"detail":     "the slug is taken",
		"code":       "slug_taken",
		"request_id": "rid-1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	if code := logRecord(t, &logs)["code"]; code != "slug_taken" {
		t.Errorf("record code = %v, want slug_taken", code)
	}
}

// ValidationProblem is a 422 validation_failed problem carrying the field errors.
func TestValidationProblem(t *testing.T) {
	fields := validate.Errors{{Field: "title", Rule: "required", Message: "is required"}}

	got := httpserver.ValidationProblem(fields)

	if got.Status != 422 || got.Code != "validation_failed" || !reflect.DeepEqual(got.Errors, []validate.FieldError(fields)) {
		t.Errorf("ValidationProblem = %+v, want status 422, code validation_failed and the field errors", got)
	}
}
