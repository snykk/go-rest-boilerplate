// Package inventory reserves the units of orders for the order module, by calling the inventory module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package inventory

import (
	"context"
	"errors"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

//go:generate go tool mockgen -source=stock.go -destination=stock_mock_test.go -package=inventory_test

// API is the part of the inventory module's API that Stock calls.
type API interface {
	// Reserve holds the items for the order, all or none, until expiresAt unless the order was placed by then. It
	// returns a *contract.OutOfStockError when the stock of a product is short.
	Reserve(ctx context.Context, orderID string, items []contract.Item, expiresAt time.Time) error
	// Release gives back what the order holds, unless the order was placed.
	Release(ctx context.Context, orderID string) error
}

// Stock implements usecase.Stock over the inventory module's API. It is safe for concurrent use when its API is.
type Stock struct {
	api API
}

var _ usecase.Stock = (*Stock)(nil)

// NewStock returns a Stock that calls api.
func NewStock(api API) *Stock {
	return &Stock{api: api}
}

// Reserve holds the items for the order. It returns a *domain.OutOfStockError naming the products that lack stock, or
// the API's error.
func (s *Stock) Reserve(ctx context.Context, orderID string, items []usecase.Item, expiresAt time.Time) error {
	asked := make([]contract.Item, len(items))
	for i, item := range items {
		asked[i] = contract.Item(item)
	}
	err := s.api.Reserve(ctx, orderID, asked, expiresAt)
	if short, ok := errors.AsType[*contract.OutOfStockError](err); ok {
		return &domain.OutOfStockError{ProductIDs: short.ProductIDs}
	}
	return err
}

// Release gives back what the order holds, unless the order was placed, or returns the API's error.
func (s *Stock) Release(ctx context.Context, orderID string) error {
	return s.api.Release(ctx, orderID)
}
