package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers POST and DELETE /products/{id}/stock-alert relative to the prefix of the group they go on. They act
// for the caller: the group must put the caller's auth.Principal in the request's context, as auth.Authenticate does,
// or they answer 401.
func (h *Handler) Routes(customer *httpserver.Router) {
	customer.HandleFunc(http.MethodPost, "/products/{id}/stock-alert", h.subscribe)
	customer.HandleFunc(http.MethodDelete, "/products/{id}/stock-alert", h.unsubscribe)
}
