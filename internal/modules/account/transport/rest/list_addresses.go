package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// listAddresses answers with every shipping address of the signed-in caller, oldest first.
//
//	@Summary	List the caller's shipping addresses
//	@Tags		account
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	addressListResponse
//	@Failure	401	{object}	httpserver.Problem	"unauthenticated"
//	@Router		/account/addresses [get]
func (h *Handler) listAddresses(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}

	views, err := h.addresses.ListAddresses(r.Context(), userID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	response := addressListResponse{Items: make([]addressResponse, len(views))}
	for i, view := range views {
		response.Items[i] = toAddressResponse(view)
	}
	httpserver.WriteJSON(w, http.StatusOK, response)
}
