package rest

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// voucherResponse is a voucher as staff see it. Amounts are in the minor unit of the store's currency.
type voucherResponse struct {
	ID   string      `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c49"`
	Code string      `json:"code" example:"WELCOME10"`
	Kind domain.Kind `json:"kind" swaggertype:"string" enums:"percent,fixed" example:"percent"`
	// Value is a percentage or an amount, by kind.
	Value       int64 `json:"value" example:"10"`
	MinSubtotal int64 `json:"min_subtotal" example:"5000"`
	// MaxDiscount is the most a percent voucher takes off; 0 means no maximum.
	MaxDiscount int64     `json:"max_discount" example:"2000"`
	ValidFrom   time.Time `json:"valid_from"`
	ValidUntil  time.Time `json:"valid_until"`
	Quota       int       `json:"quota" example:"100"`
	PerAccount  int       `json:"per_account" example:"1"`
	// Held is how many uses belong to orders that are not paid yet.
	Held int `json:"held" example:"2"`
	// Redeemed is how many uses belong to paid orders.
	Redeemed  int       `json:"redeemed" example:"40"`
	CreatedAt time.Time `json:"created_at"`
} // @name Voucher

// voucherListResponse is one page of vouchers.
type voucherListResponse struct {
	// Items is an empty array, never null, when the page holds no vouchers.
	Items  []voucherResponse `json:"items"`
	Total  int               `json:"total" example:"1"`
	Limit  int               `json:"limit" example:"20"`
	Offset int               `json:"offset" example:"0"`
} // @name VoucherList

func toVoucherListResponse(page usecase.VoucherPage) voucherListResponse {
	response := voucherListResponse{
		Items:  make([]voucherResponse, len(page.Items)),
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}
	for i, view := range page.Items {
		response.Items[i] = voucherResponse(view)
	}
	return response
}
