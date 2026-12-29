package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers the stock endpoints relative to the prefixes of the groups they go on: GET /products/{id}/stock on
// read and PUT /products/{id}/stock on write.
func (h *Handler) Routes(read, write *httpserver.Router) {
	read.HandleFunc(http.MethodGet, "/products/{id}/stock", h.getStock)
	write.HandleFunc(http.MethodPut, "/products/{id}/stock", h.setStock)
}
