package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers POST and GET /vouchers relative to the prefix of the group they go on.
func (h *Handler) Routes(staff *httpserver.Router) {
	staff.HandleFunc(http.MethodPost, "/vouchers", h.createVoucher)
	staff.HandleFunc(http.MethodGet, "/vouchers", h.listVouchers)
}
