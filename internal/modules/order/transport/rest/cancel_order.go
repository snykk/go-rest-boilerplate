package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// cancelOrder cancels a pending order of the caller, or any pending order for staff.
//
//	@Summary		Cancel an order
//	@Description	Cancels an order that is still pending. Its stock and its voucher are given back shortly after.
//	@Tags			order
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Order ID (UUID)"
//	@Success		200	{object}	orderResponse
//	@Failure		401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure		404	{object}	httpserver.Problem	"not_found, also for another customer's order"
//	@Failure		409	{object}	httpserver.Problem	"invalid_transition"
//	@Router			/orders/{id}/cancel [post]
func (h *Handler) cancelOrder(w http.ResponseWriter, r *http.Request) {
	canceller, ok := caller(w, r)
	if !ok {
		return
	}
	orderID, ok := h.orderID(w, r)
	if !ok {
		return
	}

	view, err := h.useCases.CancelOrder(r.Context(), canceller, orderID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toOrderResponse(view))
}
