package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// updateAddress replaces a shipping address of the signed-in caller.
//
//	@Summary		Replace a shipping address
//	@Description	Replaces every part of the address; a part the body leaves out becomes empty. An address of another account is not found.
//	@Tags			account
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string				true	"Address ID"
//	@Param			address	body		addressRequest		true	"The address"
//	@Success		200		{object}	addressResponse
//	@Failure		400		{object}	httpserver.Problem	"malformed_json"
//	@Failure		401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure		404		{object}	httpserver.Problem	"not_found"
//	@Failure		413		{object}	httpserver.Problem	"body_too_large"
//	@Failure		422		{object}	httpserver.Problem	"validation_failed"
//	@Router			/account/addresses/{id} [put]
func (h *Handler) updateAddress(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	var body addressRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.addresses.UpdateAddress(r.Context(), userID, r.PathValue("id"), body.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toAddressResponse(view))
}
