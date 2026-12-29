package rest

import "net/http"

// deleteAddress removes a shipping address of the signed-in caller.
//
//	@Summary	Delete a shipping address
//	@Tags		account
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path	string	true	"Address ID"
//	@Success	204
//	@Failure	401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure	404	{object}	httpserver.Problem	"not_found"
//	@Router		/account/addresses/{id} [delete]
func (h *Handler) deleteAddress(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}

	if err := h.addresses.DeleteAddress(r.Context(), userID, r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
