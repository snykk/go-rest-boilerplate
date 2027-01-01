package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// Routes registers the endpoints relative to the prefixes of the groups they go on: GET /products/{id}/reviews on read
// and POST /products/{id}/reviews on write, which acts for the caller: the group must put the caller's auth.Principal
// in the request's context, as auth.Authenticate does, or it answers 401.
func (h *Handler) Routes(read, write *httpserver.Router) {
	read.HandleFunc(http.MethodGet, "/products/{id}/reviews", h.listReviews)
	write.HandleFunc(http.MethodPost, "/products/{id}/reviews", h.createReview)
}
