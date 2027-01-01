package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// fail answers a period no report is made for with 400 invalid_query, and any other error with 500 internal, whose
// cause is logged, never returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrInvalidPeriod) {
		httpserver.WriteProblem(w, r, invalidQuery(domain.ErrInvalidPeriod.Error()))
		return
	}

	httpserver.RecordError(r, h.log, err)
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusInternalServerError,
		Code:   "internal",
		Detail: "internal server error",
	})
}

func invalidQuery(detail string) httpserver.Problem {
	return httpserver.Problem{Status: http.StatusBadRequest, Code: "invalid_query", Detail: detail}
}
