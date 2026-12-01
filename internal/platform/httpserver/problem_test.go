package httpserver_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// WriteProblem writes an RFC 9457 problem carrying the request ID of the request's context, and adds to the
// request's access record the problem's code and, for a problem that lists invalid fields, the field, cut at
// 128 bytes, and rule of each of the first 20, with their number when there are more, replacing those of an
// earlier problem.
func TestWriteProblem(t *testing.T) {
	longField := strings.Repeat("k", 200)

	tCases := []struct {
		name       string
		problems   []httpserver.Problem
		wantStatus int
		wantBody   map[string]any
		wantRecord map[string]any
	}{
		{
			name: "a problem without invalid fields adds its code",
			problems: []httpserver.Problem{{
				Status: 409,
				Code:   "slug_taken",
				Detail: "the slug is taken",
			}},
			wantStatus: 409,
			wantBody: map[string]any{
				"type":       "about:blank",
				"title":      "Conflict",
				"status":     float64(409),
				"detail":     "the slug is taken",
				"code":       "slug_taken",
				"request_id": "rid-1",
			},
			wantRecord: map[string]any{"code": "slug_taken"},
		},
		{
			name: "a validation problem adds the field and rule of each invalid field",
			problems: []httpserver.Problem{httpserver.ValidationProblem(validate.Errors{
				{Field: "title", Rule: "required", Message: "is required"},
				{Field: "slug", Rule: "max", Message: "must be at most 5 characters"},
			})},
			wantStatus: 422,
			wantBody: map[string]any{
				"type":       "about:blank",
				"title":      "Unprocessable Entity",
				"status":     float64(422),
				"detail":     "request validation failed",
				"code":       "validation_failed",
				"request_id": "rid-1",
				"errors": []any{
					map[string]any{"field": "title", "rule": "required", "message": "is required"},
					map[string]any{"field": "slug", "rule": "max", "message": "must be at most 5 characters"},
				},
			},
			wantRecord: map[string]any{
				"code": "validation_failed",
				"errors": []any{
					map[string]any{"field": "title", "rule": "required"},
					map[string]any{"field": "slug", "rule": "max"},
				},
			},
		},
		{
			name:       "a validation problem with 20 invalid fields adds them all",
			problems:   []httpserver.Problem{httpserver.ValidationProblem(requiredFields(20))},
			wantStatus: 422,
			wantBody: map[string]any{
				"type":       "about:blank",
				"title":      "Unprocessable Entity",
				"status":     float64(422),
				"detail":     "request validation failed",
				"code":       "validation_failed",
				"request_id": "rid-1",
				"errors":     decodedFields(20, true),
			},
			wantRecord: map[string]any{
				"code":   "validation_failed",
				"errors": decodedFields(20, false),
			},
		},
		{
			name:       "a validation problem with more than 20 invalid fields adds the first 20 and their number",
			problems:   []httpserver.Problem{httpserver.ValidationProblem(requiredFields(25))},
			wantStatus: 422,
			wantBody: map[string]any{
				"type":       "about:blank",
				"title":      "Unprocessable Entity",
				"status":     float64(422),
				"detail":     "request validation failed",
				"code":       "validation_failed",
				"request_id": "rid-1",
				"errors":     decodedFields(25, true),
			},
			wantRecord: map[string]any{
				"code":         "validation_failed",
				"errors":       decodedFields(20, false),
				"errors_total": float64(25),
			},
		},
		{
			name: "a field longer than 128 bytes is cut",
			problems: []httpserver.Problem{httpserver.ValidationProblem(validate.Errors{
				{Field: longField, Rule: "max", Message: "must be at most 5 characters"},
			})},
			wantStatus: 422,
			wantBody: map[string]any{
				"type":       "about:blank",
				"title":      "Unprocessable Entity",
				"status":     float64(422),
				"detail":     "request validation failed",
				"code":       "validation_failed",
				"request_id": "rid-1",
				"errors": []any{
					map[string]any{"field": longField, "rule": "max", "message": "must be at most 5 characters"},
				},
			},
			wantRecord: map[string]any{
				"code": "validation_failed",
				"errors": []any{
					map[string]any{"field": longField[:128] + "…[truncated, 200 bytes]", "rule": "max"},
				},
			},
		},
		{
			name: "a later problem replaces the code and invalid fields of an earlier one",
			problems: []httpserver.Problem{
				httpserver.ValidationProblem(requiredFields(25)),
				{
					Status: 500,
					Code:   "internal",
					Detail: "internal server error",
				},
			},
			wantStatus: 422,
			wantBody: map[string]any{
				"type":       "about:blank",
				"title":      "Unprocessable Entity",
				"status":     float64(422),
				"detail":     "request validation failed",
				"code":       "validation_failed",
				"request_id": "rid-1",
				"errors":     decodedFields(25, true),
			},
			wantRecord: map[string]any{"code": "internal"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			handler := httpserver.AccessLog(newJSONLogger(t, &logs), nil, httpserver.RequestData{})(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					httpserver.WriteProblem(w, r, tc.problems[0])
					for _, problem := range tc.problems[1:] {
						httpserver.WriteProblem(httptest.NewRecorder(), r, problem)
					}
				}))
			request := httptest.NewRequest("POST", "/v1/articles", nil)
			request = request.WithContext(requestid.With(request.Context(), "rid-1"))
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, request)

			if recorder.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tc.wantStatus)
			}
			if contentType := recorder.Header().Get("Content-Type"); contentType != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", contentType)
			}
			var body map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q is not JSON: %v", recorder.Body, err)
			}
			if !reflect.DeepEqual(body, tc.wantBody) {
				t.Errorf("body = %v, want %v", body, tc.wantBody)
			}

			record := logRecord(t, &logs)
			gotRecord := map[string]any{}
			for _, key := range []string{"code", "errors", "errors_total"} {
				if value, ok := record[key]; ok {
					gotRecord[key] = value
				}
			}
			if !reflect.DeepEqual(gotRecord, tc.wantRecord) {
				t.Errorf("record code, errors and errors_total = %v, want %v", gotRecord, tc.wantRecord)
			}
		})
	}
}

// requiredFields returns n field errors, field1 to field<n>, each failing required.
func requiredFields(n int) validate.Errors {
	fields := make(validate.Errors, n)
	for i := range fields {
		fields[i] = validate.FieldError{
			Field:   "field" + strconv.Itoa(i+1),
			Rule:    "required",
			Message: "is required",
		}
	}
	return fields
}

// decodedFields returns the first n of requiredFields as encoding/json decodes them, with their message when
// withMessage is set.
func decodedFields(n int, withMessage bool) []any {
	fields := make([]any, n)
	for i := range fields {
		field := map[string]any{
			"field": "field" + strconv.Itoa(i+1),
			"rule":  "required",
		}
		if withMessage {
			field["message"] = "is required"
		}
		fields[i] = field
	}
	return fields
}

// ValidationProblem is a 422 validation_failed problem carrying the field errors.
func TestValidationProblem(t *testing.T) {
	fields := validate.Errors{{Field: "title", Rule: "required", Message: "is required"}}

	got := httpserver.ValidationProblem(fields)

	if got.Status != 422 || got.Code != "validation_failed" || !reflect.DeepEqual(got.Errors, []validate.FieldError(fields)) {
		t.Errorf("ValidationProblem = %+v, want status 422, code validation_failed and the field errors", got)
	}
}
