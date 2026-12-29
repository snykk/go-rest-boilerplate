package rest

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// updateProductRequest is the body of PUT /v1/products/{id}.
type updateProductRequest struct {
	// SKU is 1 to 64 characters of A-Z, 0-9 and "-".
	SKU string `json:"sku" validate:"required" example:"MUG-01"`
	// Name is 1 to 200 characters.
	Name string `json:"name" validate:"required" example:"Mug"`
	// Description is at most 5000 characters.
	Description string `json:"description" example:"Holds tea."`
	CategoryID  string `json:"category_id" validate:"required,uuid" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c47"`
	// Price is in the minor unit of the store's currency, from 1 to 1000000000000: 1250 USD is $12.50.
	Price int64 `json:"price" validate:"required" example:"1250"`
	// Active brings a deactivated product back or takes one out; absent or null leaves it as it is.
	Active *bool `json:"active" example:"true"`
} // @name UpdateProductRequest

// updateProduct replaces a product.
//
//	@Summary		Replace a product
//	@Description	Replaces every part of the product, active or not. Orders already placed keep the name and the price they were placed with.
//	@Tags			catalog
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Product ID (UUID)"
//	@Param			product	body		updateProductRequest	true	"The product"
//	@Success		200		{object}	productResponse
//	@Failure		400		{object}	httpserver.Problem	"malformed_json"
//	@Failure		401		{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403		{object}	httpserver.Problem	"forbidden"
//	@Failure		404		{object}	httpserver.Problem	"not_found"
//	@Failure		409		{object}	httpserver.Problem	"sku_taken"
//	@Failure		413		{object}	httpserver.Problem	"body_too_large"
//	@Failure		422		{object}	httpserver.Problem	"validation_failed"
//	@Router			/products/{id} [put]
func (h *Handler) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body updateProductRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.products.UpdateProduct(r.Context(), id, usecase.ProductInput{
		SKU:         body.SKU,
		Name:        body.Name,
		Description: body.Description,
		CategoryID:  body.CategoryID,
		Price:       body.Price,
	}, body.Active)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toProductResponse(view))
}
