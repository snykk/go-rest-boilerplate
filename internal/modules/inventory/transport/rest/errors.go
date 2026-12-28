package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// fail answers err with the problem of the domain error it is: 404 not_found for an unknown product and 422
// validation_failed for a refused count. Any other error is answered 500 internal, and its cause is logged, never
// returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var problem httpserver.Problem
	switch {
	case errors.Is(err, domain.ErrProductNotFound):
		problem = httpserver.Problem{Status: http.StatusNotFound, Code: "not_found", Detail: err.Error()}
	case errors.Is(err, domain.ErrInvalidOnHand):
		problem = httpserver.ValidationProblem(validate.Errors{{
			Field:   "on_hand",
			Rule:    "on_hand",
			Message: err.Error(),
		}})
	default:
		httpserver.RecordError(r, h.log, err)
		problem = httpserver.Problem{
			Status: http.StatusInternalServerError,
			Code:   "internal",
			Detail: "internal server error",
		}
	}
	httpserver.WriteProblem(w, r, problem)
}
