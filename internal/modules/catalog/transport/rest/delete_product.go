package rest

import "net/http"

// deleteProduct takes a product out of the catalog. It stays in the store, so the orders that hold it keep naming it.
//
//	@Summary		Deactivate a product
//	@Description	Takes the product out of the catalog; PUT with active true brings it back.
//	@Tags			catalog
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Product ID (UUID)"
//	@Success		204
//	@Failure		401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403	{object}	httpserver.Problem	"forbidden"
//	@Failure		404	{object}	httpserver.Problem	"not_found"
//	@Router			/products/{id} [delete]
func (h *Handler) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}

	if err := h.products.DeactivateProduct(r.Context(), id); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
