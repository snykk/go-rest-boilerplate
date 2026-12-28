package rest

import (
	"log/slog"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// checkoutRequest is the body of POST /v1/checkout.
type checkoutRequest struct {
	// AddressID is one of the caller's addresses, as GET /v1/account/addresses lists them.
	AddressID string `json:"address_id" validate:"required" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c45"`
	// VoucherCode, in any case, is the voucher to use; empty or absent means none.
	VoucherCode string `json:"voucher_code" example:"WELCOME10"`
} // @name CheckoutRequest

// checkout orders what is in the caller's cart.
//
//	@Summary		Check out the cart
//	@Description	Orders what is in the caller's cart at the prices of now, with its stock reserved and its voucher held until expires_at; an order not paid by then is cancelled. Sent again with the same Idempotency-Key, the request gets the first answer.
//	@Tags			checkout
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Idempotency-Key	header		string			true	"A key of the client's own for this checkout, at most 64 printable ASCII characters"
//	@Param			checkout		body		checkoutRequest	true	"Where the order goes and the voucher it uses"
//	@Success		201				{object}	orderResponse
//	@Failure		400				{object}	httpserver.Problem	"malformed_json, idempotency_key_required or invalid_idempotency_key"
//	@Failure		401				{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403				{object}	httpserver.Problem	"forbidden"
//	@Failure		409				{object}	httpserver.Problem	"cart_empty, product_unavailable, out_of_stock, voucher_exhausted, voucher_already_used or idempotency_key_in_use"
//	@Failure		413				{object}	httpserver.Problem	"body_too_large"
//	@Failure		422				{object}	httpserver.Problem	"validation_failed or idempotency_key_reused"
//	@Failure		429				{object}	httpserver.Problem	"rate_limited"
//	@Failure		503				{object}	httpserver.Problem	"unavailable"
//	@Router			/checkout [post]
func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	customer, ok := caller(w, r)
	if !ok {
		return
	}
	var body checkoutRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.useCases.Checkout(r.Context(), usecase.CheckoutInput{
		AccountID:   customer.AccountID,
		AddressID:   body.AddressID,
		VoucherCode: body.VoucherCode,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.AddLogAttrs(r.Context(), slog.String("order_id", view.ID))
	httpserver.WriteJSON(w, http.StatusCreated, toOrderResponse(view))
}
