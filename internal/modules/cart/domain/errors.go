package domain

import "errors"

// Errors of the cart rules. Their messages are written for API clients and are safe to return to them.
var (
	ErrInvalidQuantity = errors.New("quantity must be from 0 to 99")
	ErrCartFull        = errors.New("the cart already holds 50 products")
	ErrProductNotFound = errors.New("product not found")
)
