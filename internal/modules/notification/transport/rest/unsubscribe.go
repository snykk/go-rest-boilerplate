package rest

import "net/http"

// unsubscribe removes the caller's alert for the product.
//
//	@Summary		Stop waiting for a product
//	@Description	Removes what the caller asked for with POST. It succeeds as well when there is nothing to remove.
//	@Tags			notification
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Product ID (UUID)"
//	@Success		204
//	@Failure		401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403	{object}	httpserver.Problem	"forbidden"
//	@Failure		404	{object}	httpserver.Problem	"not_found: the ID is not a UUID"
//	@Router			/products/{id}/stock-alert [delete]
func (h *Handler) unsubscribe(w http.ResponseWriter, r *http.Request) {
	accountID, productID, ok := h.target(w, r)
	if !ok {
		return
	}

	if err := h.useCases.Unsubscribe(r.Context(), accountID, productID); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
