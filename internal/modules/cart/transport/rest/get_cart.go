package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// getCart returns the caller's cart.
//
//	@Summary		Get the cart
//	@Description	The caller's cart at the catalog's prices now.
//	@Tags			cart
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	cartResponse
//	@Failure		401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403	{object}	httpserver.Problem	"forbidden"
//	@Router			/cart [get]
func (h *Handler) getCart(w http.ResponseWriter, r *http.Request) {
	accountID, ok := caller(w, r)
	if !ok {
		return
	}

	view, err := h.useCases.GetCart(r.Context(), accountID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toCartResponse(view))
}
