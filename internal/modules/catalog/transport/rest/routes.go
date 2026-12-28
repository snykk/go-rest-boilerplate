package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers the catalog endpoints relative to the prefixes of the groups they go on: on read, GET /products,
// /products/{id} and /categories; on write, POST /products, PUT and DELETE /products/{id}, POST /categories, and PUT
// and DELETE /categories/{id}.
func (h *Handler) Routes(read, write *httpserver.Router) {
	read.HandleFunc(http.MethodGet, "/products", h.listProducts)
	read.HandleFunc(http.MethodGet, "/products/{id}", h.getProduct)
	read.HandleFunc(http.MethodGet, "/categories", h.listCategories)

	write.HandleFunc(http.MethodPost, "/products", h.createProduct)
	write.HandleFunc(http.MethodPut, "/products/{id}", h.updateProduct)
	write.HandleFunc(http.MethodDelete, "/products/{id}", h.deleteProduct)
	write.HandleFunc(http.MethodPost, "/categories", h.createCategory)
	write.HandleFunc(http.MethodPut, "/categories/{id}", h.updateCategory)
	write.HandleFunc(http.MethodDelete, "/categories/{id}", h.deleteCategory)
}
