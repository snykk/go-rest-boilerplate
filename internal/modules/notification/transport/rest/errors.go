package rest

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// fail answers err with 404 not_found for a product the store does not sell. Any other error is answered 500 internal,
// and its cause is logged, never returned.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrProductNotFound) {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusNotFound,
			Code:   "not_found",
			Detail: err.Error(),
		})
		return
	}
	httpserver.RecordError(r, h.log, err)
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusInternalServerError,
		Code:   "internal",
		Detail: "internal server error",
	})
}
