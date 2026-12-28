package rest

import (
	"log/slog"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// startPayment starts the payment of an order of the caller.
//
//	@Summary		Pay an order
//	@Description	Starts the payment of the caller's order at the payment provider, where the buyer then confirms it at confirm_url. The provider tells the store what became of it. While a payment waits to be confirmed, it is returned again; a failed one is followed by a new one. Sent again with the same Idempotency-Key, the request gets the first answer.
//	@Tags			payment
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id				path		string	true	"Order ID (UUID)"
//	@Param			Idempotency-Key	header		string	true	"A key of the client's own for this payment, at most 64 printable ASCII characters"
//	@Success		201				{object}	paymentResponse
//	@Failure		400				{object}	httpserver.Problem	"idempotency_key_required or invalid_idempotency_key"
//	@Failure		401				{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403				{object}	httpserver.Problem	"forbidden"
//	@Failure		404				{object}	httpserver.Problem	"not_found, also for another customer's order"
//	@Failure		409				{object}	httpserver.Problem	"order_not_payable or idempotency_key_in_use"
//	@Failure		422				{object}	httpserver.Problem	"idempotency_key_reused"
//	@Failure		429				{object}	httpserver.Problem	"rate_limited"
//	@Failure		503				{object}	httpserver.Problem	"payment_provider_unavailable or unavailable"
//	@Router			/orders/{id}/payment [post]
func (h *Handler) startPayment(w http.ResponseWriter, r *http.Request) {
	customer, ok := caller(w, r)
	if !ok {
		return
	}
	orderID, ok := h.orderID(w, r)
	if !ok {
		return
	}

	view, err := h.useCases.StartPayment(r.Context(), customer.AccountID, orderID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.AddLogAttrs(r.Context(), slog.String("payment_id", view.ID))
	httpserver.WriteJSON(w, http.StatusCreated, toPaymentResponse(view))
}
