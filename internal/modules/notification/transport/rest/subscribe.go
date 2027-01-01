package rest

import "net/http"

// subscribe has the caller emailed once the product is available again.
//
//	@Summary		Ask for an email when a product is back in stock
//	@Description	Emails the caller, once, the next time the product becomes available after it was sold out. Asking again while waiting changes nothing.
//	@Tags			notification
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Product ID (UUID)"
//	@Success		204
//	@Failure		401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403	{object}	httpserver.Problem	"forbidden"
//	@Failure		404	{object}	httpserver.Problem	"not_found"
//	@Router			/products/{id}/stock-alert [post]
func (h *Handler) subscribe(w http.ResponseWriter, r *http.Request) {
	accountID, productID, ok := h.target(w, r)
	if !ok {
		return
	}

	if err := h.useCases.Subscribe(r.Context(), accountID, productID); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
