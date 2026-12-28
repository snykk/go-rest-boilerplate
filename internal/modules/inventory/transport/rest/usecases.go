// Package rest serves the stock use cases as a JSON API, with RFC 9457 problems for errors.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the stock use cases; *usecase.StockUsecase satisfies it, and its methods
// name the domain errors each call returns.
type UseCases interface {
	// Stock returns the stock of a product.
	Stock(ctx context.Context, productID string) (usecase.StockView, error)
	// SetStock records a count of the units of a product.
	SetStock(ctx context.Context, productID string, onHand int) (usecase.StockView, error)
}

var _ UseCases = (*usecase.StockUsecase)(nil)
