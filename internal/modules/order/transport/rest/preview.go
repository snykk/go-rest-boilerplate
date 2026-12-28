package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// previewRequest is the body of POST /v1/checkout/preview.
type previewRequest struct {
	// VoucherCode, in any case, is the voucher to try; empty or absent means none.
	VoucherCode string `json:"voucher_code" example:"WELCOME10"`
} // @name CheckoutPreviewRequest

// previewResponse is what a checkout would cost now. Amounts are in the minor unit of the currency.
type previewResponse struct {
	Lines    []lineResponse `json:"lines"`
	Currency string         `json:"currency" example:"USD"`
	Subtotal int64          `json:"subtotal" example:"2500"`
	Voucher  string         `json:"voucher_code,omitempty" example:"WELCOME10"`
	Discount int64          `json:"discount" example:"250"`
	Total    int64          `json:"total" example:"2250"`
} // @name CheckoutPreview

// preview prices the caller's cart as a checkout would.
//
//	@Summary		Preview the checkout
//	@Description	Prices the caller's cart now, with a voucher's discount when a code is given. Nothing is held for the caller, so a checkout may still find the stock or the voucher gone.
//	@Tags			checkout
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			preview	body		previewRequest	true	"The voucher to try"
//	@Success		200		{object}	previewResponse
//	@Failure		400		{object}	httpserver.Problem	"malformed_json"
//	@Failure		401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403		{object}	httpserver.Problem	"forbidden"
//	@Failure		409		{object}	httpserver.Problem	"cart_empty, product_unavailable, voucher_exhausted or voucher_already_used"
//	@Failure		413		{object}	httpserver.Problem	"body_too_large"
//	@Failure		422		{object}	httpserver.Problem	"validation_failed"
//	@Failure		429		{object}	httpserver.Problem	"rate_limited"
//	@Router			/checkout/preview [post]
func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	customer, ok := caller(w, r)
	if !ok {
		return
	}
	var body previewRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.useCases.Preview(r.Context(), customer.AccountID, body.VoucherCode)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, previewResponse{
		Lines:    toLineResponses(view.Lines),
		Currency: view.Currency,
		Subtotal: view.Subtotal,
		Voucher:  view.VoucherCode,
		Discount: view.Discount,
		Total:    view.Total,
	})
}
