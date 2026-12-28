package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// getOrder returns an order of the caller, or any order to staff.
//
//	@Summary	Get an order
//	@Tags		order
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Order ID (UUID)"
//	@Success	200	{object}	orderResponse
//	@Failure	401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure	404	{object}	httpserver.Problem	"not_found, also for another customer's order"
//	@Router		/orders/{id} [get]
func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	reader, ok := caller(w, r)
	if !ok {
		return
	}
	orderID, ok := h.orderID(w, r)
	if !ok {
		return
	}

	view, err := h.useCases.GetOrder(r.Context(), reader, orderID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toOrderResponse(view))
}
