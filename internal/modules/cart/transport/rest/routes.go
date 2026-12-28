package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers GET and DELETE /cart and PUT /cart/items/{product_id} relative to the prefix of the group they go
// on. They act for the caller: the group must put the caller's auth.Principal in the request's context, as
// auth.Authenticate does, or they answer 401.
func (h *Handler) Routes(customer *httpserver.Router) {
	customer.HandleFunc(http.MethodGet, "/cart", h.getCart)
	customer.HandleFunc(http.MethodPut, "/cart/items/{product_id}", h.setItem)
	customer.HandleFunc(http.MethodDelete, "/cart", h.clearCart)
}
