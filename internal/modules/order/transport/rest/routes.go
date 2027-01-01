package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers the endpoints relative to the prefixes of the groups they go on: GET /orders, GET /orders/{id} and
// POST /orders/{id}/cancel on orders, POST /orders/{id}/ship and POST /orders/{id}/deliver on staff, POST
// /checkout/preview on preview and POST /checkout on checkout. Those on staff serve whoever the group lets through. The
// others act for the caller: each group must put the caller's auth.Principal in the request's context, as
// auth.Authenticate does, or they answer 401. The group of POST /checkout must also let a repeated Idempotency-Key
// through only once.
func (h *Handler) Routes(orders, staff, preview, checkout *httpserver.Router) {
	orders.HandleFunc(http.MethodGet, "/orders", h.listOrders)
	orders.HandleFunc(http.MethodGet, "/orders/{id}", h.getOrder)
	orders.HandleFunc(http.MethodPost, "/orders/{id}/cancel", h.cancelOrder)
	staff.HandleFunc(http.MethodPost, "/orders/{id}/ship", h.shipOrder)
	staff.HandleFunc(http.MethodPost, "/orders/{id}/deliver", h.deliverOrder)
	preview.HandleFunc(http.MethodPost, "/checkout/preview", h.preview)
	checkout.HandleFunc(http.MethodPost, "/checkout", h.checkout)
}
