package rest

import "github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"

// cartResponse is a customer's cart at the catalog's prices now.
type cartResponse struct {
	// Items is an empty array, never null, when the cart is empty. They are in the order they were added.
	Items []cartItemResponse `json:"items"`
	// Subtotal is the total of the available items, in the minor unit of the currency.
	Subtotal int64 `json:"subtotal" example:"2500"`
	// Currency is absent when no item is available.
	Currency string `json:"currency,omitempty" example:"USD"`
} // @name Cart

// cartItemResponse is a product in a cart.
type cartItemResponse struct {
	ProductID string `json:"product_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c46"`
	// Name is empty, and Price and Total are 0, when the item is not available.
	Name     string `json:"name" example:"Stoneware mug"`
	Price    int64  `json:"price" example:"1250"`
	Quantity int    `json:"quantity" example:"2"`
	Total    int64  `json:"total" example:"2500"`
	// Available is whether the store still sells the product; whether it is in stock is another question, which GET
	// /v1/products/{id}/stock answers. An item that is not available counts for nothing in the subtotal.
	Available bool `json:"available" example:"true"`
} // @name CartItem

func toCartResponse(view usecase.CartView) cartResponse {
	response := cartResponse{
		Items:    make([]cartItemResponse, len(view.Items)),
		Subtotal: view.Subtotal,
		Currency: view.Currency,
	}
	for i, item := range view.Items {
		response.Items[i] = cartItemResponse(item)
	}
	return response
}
