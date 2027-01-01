package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// fields are the request fields whose value each domain error refuses.
var fields = []struct {
	err   error
	field string
}{
	{err: domain.ErrInvalidRating, field: "rating"},
	{err: domain.ErrInvalidBody, field: "body"},
}

// refusals are the statuses and the problem codes of the other domain errors.
var refusals = []struct {
	err    error
	status int
	code   string
}{
	{err: domain.ErrProductNotFound, status: http.StatusNotFound, code: "not_found"},
	{err: domain.ErrNotAllowed, status: http.StatusForbidden, code: "review_not_allowed"},
	{err: domain.ErrReviewExists, status: http.StatusConflict, code: "review_exists"},
}

// fail answers err with the problem of the domain error it is: 422 validation_failed naming a field, 404 not_found, 403
// review_not_allowed or 409 review_exists. Any other error is answered 500 internal, and its cause is logged, never
// returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	for _, refused := range fields {
		if errors.Is(err, refused.err) {
			httpserver.WriteProblem(w, r, httpserver.ValidationProblem(validate.Errors{{
				Field:   refused.field,
				Rule:    refused.field,
				Message: refused.err.Error(),
			}}))
			return
		}
	}
	for _, refusal := range refusals {
		if errors.Is(err, refusal.err) {
			httpserver.WriteProblem(w, r, httpserver.Problem{
				Status: refusal.status,
				Code:   refusal.code,
				Detail: refusal.err.Error(),
			})
			return
		}
	}

	httpserver.RecordError(r, h.log, err)
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusInternalServerError,
		Code:   "internal",
		Detail: "internal server error",
	})
}
