package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// createAddress stores a new shipping address of the signed-in caller.
//
//	@Summary	Add a shipping address
//	@Tags		account
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		address	body		addressRequest		true	"The new address"
//	@Success	201		{object}	addressResponse
//	@Failure	400		{object}	httpserver.Problem	"malformed_json"
//	@Failure	401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure	409		{object}	httpserver.Problem	"address_limit_reached, when the caller already holds 10"
//	@Failure	413		{object}	httpserver.Problem	"body_too_large"
//	@Failure	422		{object}	httpserver.Problem	"validation_failed"
//	@Router		/account/addresses [post]
func (h *Handler) createAddress(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	var body addressRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.addresses.CreateAddress(r.Context(), userID, body.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusCreated, toAddressResponse(view))
}
