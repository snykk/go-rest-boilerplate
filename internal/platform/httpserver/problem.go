package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// Problem is an RFC 9457 problem document with the extension members code, request_id and errors.
type Problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	// Code is a stable, machine-readable error code such as "slug_taken".
	Code      string `json:"code"`
	RequestID string `json:"request_id,omitempty"`
	// Errors lists the invalid fields of a validation problem.
	Errors []validate.FieldError `json:"errors,omitempty"`
} // @name Problem

// maxLoggedFieldErrors is the most invalid fields of a problem an access record lists.
const maxLoggedFieldErrors = 20

// maxLoggedFieldBytes is the longest field name an access record keeps.
const maxLoggedFieldBytes = 128

// WriteProblem writes problem as application/problem+json with status problem.Status, and adds to the access
// record of r (see AddLogAttrs) code, the problem's code, and, when problem.Errors lists invalid fields,
// errors, the field and rule of each of the first 20, with errors_total, their number, when there are more. A
// field longer than 128 bytes is cut as AccessLog cuts a path. The three replace an earlier code, errors and
// errors_total together, so a problem without invalid fields leaves the record no errors. An empty Type
// becomes "about:blank", an empty Title the status text, and an empty RequestID the request ID of r's
// context.
func WriteProblem(w http.ResponseWriter, r *http.Request, problem Problem) {
	if problem.Type == "" {
		problem.Type = "about:blank"
	}
	if problem.Title == "" {
		problem.Title = http.StatusText(problem.Status)
	}
	if problem.RequestID == "" {
		problem.RequestID = requestid.From(r.Context())
	}

	if collected, ok := logAttrsFrom(r.Context()); ok {
		collected.replace([]string{"code", "errors", "errors_total"}, problemLogAttrs(problem))
	}

	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(problem.Status)
	_ = json.NewEncoder(w).Encode(problem)
}

// loggedFieldError is what an access record keeps of a validate.FieldError, whose message only restates
// the rule.
type loggedFieldError struct {
	Field string `json:"field"`
	Rule  string `json:"rule"`
}

// problemLogAttrs returns the attributes WriteProblem adds to an access record for problem.
func problemLogAttrs(problem Problem) []slog.Attr {
	attrs := []slog.Attr{slog.String("code", problem.Code)}
	if len(problem.Errors) == 0 {
		return attrs
	}

	logged := make([]loggedFieldError, min(len(problem.Errors), maxLoggedFieldErrors))
	for i := range logged {
		logged[i] = loggedFieldError{
			Field: cut(problem.Errors[i].Field, maxLoggedFieldBytes),
			Rule:  problem.Errors[i].Rule,
		}
	}
	attrs = append(attrs, slog.Any("errors", logged))
	if len(problem.Errors) > maxLoggedFieldErrors {
		attrs = append(attrs, slog.Int("errors_total", len(problem.Errors)))
	}
	return attrs
}

// ValidationProblem is the 422 validation_failed problem that lists fields.
func ValidationProblem(fields validate.Errors) Problem {
	return Problem{
		Status: http.StatusUnprocessableEntity,
		Code:   "validation_failed",
		Detail: "request validation failed",
		Errors: fields,
	}
}
