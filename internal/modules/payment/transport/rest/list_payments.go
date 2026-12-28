package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// listPayments returns every payment of an order of the caller, or of any order to staff.
//
//	@Summary	List the payments of an order
//	@Tags		payment
//	@Produce	json
//	@Security	BearerAuth
//	@Param		id	path		string	true	"Order ID (UUID)"
//	@Success	200	{object}	paymentListResponse
//	@Failure	401	{object}	httpserver.Problem	"unauthenticated"
//	@Failure	404	{object}	httpserver.Problem	"not_found, for an order without payments and for another customer's"
//	@Router		/orders/{id}/payment [get]
func (h *Handler) listPayments(w http.ResponseWriter, r *http.Request) {
	reader, ok := caller(w, r)
	if !ok {
		return
	}
	orderID, ok := h.orderID(w, r)
	if !ok {
		return
	}

	views, err := h.useCases.ListPayments(r.Context(), reader, orderID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toPaymentListResponse(views))
}
