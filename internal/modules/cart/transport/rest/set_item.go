package rest

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// setItemRequest is the body of PUT /v1/cart/items/{product_id}.
type setItemRequest struct {
	// Quantity is the number of units the cart is to hold, from 0 to 99; 0 removes the product.
	Quantity *int `json:"quantity" validate:"required" example:"2"`
} // @name SetCartItemRequest

// setItem puts a product in the caller's cart.
//
//	@Summary		Set a product's quantity in the cart
//	@Description	Puts the product in the cart, replaces its quantity, or removes it with 0. A cart holds 50 products at most.
//	@Tags			cart
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			product_id	path		string			true	"Product ID (UUID)"
//	@Param			item		body		setItemRequest	true	"The quantity"
//	@Success		200			{object}	cartResponse
//	@Failure		400			{object}	httpserver.Problem	"malformed_json"
//	@Failure		401			{object}	httpserver.Problem	"unauthenticated"
//	@Failure		403			{object}	httpserver.Problem	"forbidden"
//	@Failure		404			{object}	httpserver.Problem	"not_found"
//	@Failure		409			{object}	httpserver.Problem	"cart_full"
//	@Failure		413			{object}	httpserver.Problem	"body_too_large"
//	@Failure		422			{object}	httpserver.Problem	"validation_failed"
//	@Router			/cart/items/{product_id} [put]
func (h *Handler) setItem(w http.ResponseWriter, r *http.Request) {
	accountID, ok := caller(w, r)
	if !ok {
		return
	}
	productID, err := uuid.Parse(r.PathValue("product_id"))
	if err != nil {
		h.fail(w, r, domain.ErrProductNotFound)
		return
	}
	var body setItemRequest
	if !h.decode(w, r, &body) {
		return
	}

	view, err := h.useCases.SetItem(r.Context(), accountID, productID.String(), *body.Quantity)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, toCartResponse(view))
}
