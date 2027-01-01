package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers the endpoints relative to the prefix of staff: GET /reports/sales. They serve whoever the group lets
// through.
func (h *Handler) Routes(staff *httpserver.Router) {
	staff.HandleFunc(http.MethodGet, "/reports/sales", h.sales)
}
