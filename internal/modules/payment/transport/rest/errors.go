package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// problems are the statuses and the problem codes of the domain errors.
var problems = []struct {
	err    error
	status int
	code   string
}{
	{err: domain.ErrOrderNotFound, status: http.StatusNotFound, code: "not_found"},
	{err: domain.ErrPaymentNotFound, status: http.StatusNotFound, code: "not_found"},
	{err: domain.ErrOrderNotPayable, status: http.StatusConflict, code: "order_not_payable"},
	{err: domain.ErrProviderUnavailable, status: http.StatusServiceUnavailable, code: "payment_provider_unavailable"},
}

// fail answers err with the problem of the domain error it is, or 500 internal for any other. The cause of a 5xx is
// logged, never returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	problem := httpserver.Problem{
		Status: http.StatusInternalServerError,
		Code:   "internal",
		Detail: "internal server error",
	}
	for _, known := range problems {
		if errors.Is(err, known.err) {
			problem = httpserver.Problem{Status: known.status, Code: known.code, Detail: known.err.Error()}
			break
		}
	}

	if problem.Status >= http.StatusInternalServerError {
		httpserver.RecordError(r, h.log, err)
	}
	httpserver.WriteProblem(w, r, problem)
}
