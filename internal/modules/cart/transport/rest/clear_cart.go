package rest

import "net/http"

// clearCart empties the caller's cart.
//
//	@Summary	Empty the cart
//	@Tags		cart
//	@Produce	json
//	@Security	BearerAuth
//	@Success	204
//	@Failure	401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure	403	{object}	httpserver.Problem	"forbidden"
//	@Router		/cart [delete]
func (h *Handler) clearCart(w http.ResponseWriter, r *http.Request) {
	accountID, ok := caller(w, r)
	if !ok {
		return
	}

	if err := h.useCases.ClearCart(r.Context(), accountID); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
