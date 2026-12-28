package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// setStockRequest is the body of PUT /v1/products/{id}/stock.
type setStockRequest struct {
	// OnHand is the number of units in the store, from 0 to 1000000, those reserved for unpaid orders included.
	OnHand *int `json:"on_hand" validate:"required" example:"10"`
} // @name SetStockRequest

// stockLevelResponse is the stock of a product as staff see it.
type stockLevelResponse struct {
	ProductID string `json:"product_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"`
	// OnHand is the number of units in the store, the reserved ones included.
	OnHand int `json:"on_hand" example:"10"`
	// Reserved is the number of units held for orders that are not paid yet.
	Reserved int `json:"reserved" example:"3"`
	// Available is how many units an order may still take.
	Available int `json:"available" example:"7"`
} // @name StockLevel

// setStock records a restock or a count.
//
//	@Summary		Set the stock of a product
//	@Description	Records how many units are in the store, after a restock or a count. Units reserved for unpaid orders stay reserved.
//	@Tags			inventory
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string			true	"Product ID (UUID)"
//	@Param			stock	body		setStockRequest	true	"The count"
//	@Success		200		{object}	stockLevelResponse
//	@Failure		400		{object}	httpserver.Problem	"malformed_json"
//	@Failure		401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403		{object}	httpserver.Problem	"forbidden"
//	@Failure		404		{object}	httpserver.Problem	"not_found"
//	@Failure		413		{object}	httpserver.Problem	"body_too_large"
//	@Failure		422		{object}	httpserver.Problem	"validation_failed"
//	@Router			/products/{id}/stock [put]
func (h *Handler) setStock(w http.ResponseWriter, r *http.Request) {
	productID, ok := h.productID(w, r)
	if !ok {
		return
	}
	var body setStockRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.useCases.SetStock(r.Context(), productID, *body.OnHand)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, stockLevelResponse(view))
}
