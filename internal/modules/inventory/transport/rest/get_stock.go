package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// stockResponse is the stock of a product as anyone sees it.
type stockResponse struct {
	ProductID string `json:"product_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"`
	// Available is how many units an order may still take.
	Available int  `json:"available" example:"7"`
	InStock   bool `json:"in_stock" example:"true"`
} // @name Stock

// getStock returns how many units of a product can still be ordered.
//
//	@Summary	Get the stock of a product
//	@Tags		inventory
//	@Produce	json
//	@Param		id	path		string	true	"Product ID (UUID)"
//	@Success	200	{object}	stockResponse
//	@Failure	404	{object}	httpserver.Problem	"not_found"
//	@Router		/products/{id}/stock [get]
func (h *Handler) getStock(w http.ResponseWriter, r *http.Request) {
	productID, ok := h.productID(w, r)
	if !ok {
		return
	}

	view, err := h.useCases.Stock(r.Context(), productID)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, stockResponse{
		ProductID: view.ProductID,
		Available: view.Available,
		InStock:   view.Available > 0,
	})
}
