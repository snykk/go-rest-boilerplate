package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// deliverOrder records that a shipped order reached its customer.
//
//	@Summary		Deliver an order
//	@Description	Records that a shipped order reached its customer, who is emailed shortly after.
//	@Tags			order
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Order ID (UUID)"
//	@Success		200	{object}	orderResponse
//	@Failure		401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403	{object}	httpserver.Problem	"forbidden"
//	@Failure		404	{object}	httpserver.Problem	"not_found"
//	@Failure		409	{object}	httpserver.Problem	"invalid_transition"
//	@Router			/orders/{id}/deliver [post]
func (h *Handler) deliverOrder(w http.ResponseWriter, r *http.Request) {
	orderID, ok := h.orderID(w, r)
	if !ok {
		return
	}

	view, err := h.useCases.DeliverOrder(r.Context(), orderID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toOrderResponse(view))
}
