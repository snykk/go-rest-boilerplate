package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// getProduct returns one active product.
//
//	@Summary	Get a product
//	@Tags		catalog
//	@Produce	json
//	@Param		id	path		string	true	"Product ID (UUID)"
//	@Success	200	{object}	productResponse
//	@Failure	404	{object}	httpserver.Problem	"not_found"
//	@Router		/products/{id} [get]
func (h *Handler) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	view, err := h.products.Product(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toProductResponse(view))
}
