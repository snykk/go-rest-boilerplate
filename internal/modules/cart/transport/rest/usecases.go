// Package rest serves the cart use cases as a JSON API, with RFC 9457 problems for errors.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the cart use cases; *usecase.CartUsecase satisfies it, and its methods name
// the domain errors each call returns.
type UseCases interface {
	// GetCart returns the account's cart at the catalog's prices now.
	GetCart(ctx context.Context, accountID string) (usecase.CartView, error)
	// SetItem puts quantity units of the product in the account's cart, 0 of them to remove it, and returns the cart.
	SetItem(ctx context.Context, accountID, productID string, quantity int) (usecase.CartView, error)
	// ClearCart takes every product out of the account's cart.
	ClearCart(ctx context.Context, accountID string) error
}

var _ UseCases = (*usecase.CartUsecase)(nil)
