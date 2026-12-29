package rest

import (
	"net/http"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// createVoucherRequest is the body of POST /v1/vouchers. Amounts are in the minor unit of the store's currency.
type createVoucherRequest struct {
	// Code is 1 to 32 characters of A-Z, 0-9 and "-"; customers may write it in any case.
	Code string `json:"code" validate:"required" example:"WELCOME10"`
	Kind string `json:"kind" validate:"required" enums:"percent,fixed" example:"percent"`
	// Value is a percentage from 1 to 100, or an amount above 0, by kind.
	Value int64 `json:"value" validate:"required" example:"10"`
	// MinSubtotal is the lowest subtotal the voucher applies to; 0 or absent means any.
	MinSubtotal int64 `json:"min_subtotal" example:"5000"`
	// MaxDiscount is the most a percent voucher takes off; 0 or absent means no maximum.
	MaxDiscount int64 `json:"max_discount" example:"2000"`
	// ValidFrom is the first moment the voucher applies, and ValidUntil the first at which it no longer does.
	ValidFrom  time.Time `json:"valid_from" validate:"required"`
	ValidUntil time.Time `json:"valid_until" validate:"required"`
	// Quota is how many orders may use the voucher, up to 1000000.
	Quota int `json:"quota" validate:"required" example:"100"`
	// PerAccount is how many orders of one account may; 1 when absent.
	PerAccount *int `json:"per_account" example:"1"`
} // @name CreateVoucherRequest

func (r createVoucherRequest) terms() domain.Terms {
	terms := domain.Terms{
		Code:        r.Code,
		Kind:        domain.Kind(r.Kind),
		Value:       r.Value,
		MinSubtotal: r.MinSubtotal,
		MaxDiscount: r.MaxDiscount,
		ValidFrom:   r.ValidFrom,
		ValidUntil:  r.ValidUntil,
		Quota:       r.Quota,
		PerAccount:  1,
	}
	if r.PerAccount != nil {
		terms.PerAccount = *r.PerAccount
	}
	return terms
}

// createVoucher stores a new voucher.
//
//	@Summary	Create a voucher
//	@Tags		voucher
//	@Accept		json
//	@Produce	json
//	@Security	BearerAuth
//	@Param		voucher	body		createVoucherRequest	true	"The new voucher"
//	@Success	201		{object}	voucherResponse
//	@Failure	400		{object}	httpserver.Problem	"malformed_json"
//	@Failure	401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure	403		{object}	httpserver.Problem	"forbidden"
//	@Failure	409		{object}	httpserver.Problem	"voucher_code_taken"
//	@Failure	413		{object}	httpserver.Problem	"body_too_large"
//	@Failure	422		{object}	httpserver.Problem	"validation_failed"
//	@Router		/vouchers [post]
func (h *Handler) createVoucher(w http.ResponseWriter, r *http.Request) {
	var body createVoucherRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.useCases.CreateVoucher(r.Context(), body.terms())
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusCreated, voucherResponse(view))
}
