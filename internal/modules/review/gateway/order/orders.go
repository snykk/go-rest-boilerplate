// Package order tells the review module what a customer received, by asking the order module's API: an anti-corruption
// layer that keeps that module's model out of this one.
package order

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

// API is the part of the order module's API that Orders asks.
type API interface {
	// HasDelivered reports whether an order of the account with the product was delivered.
	HasDelivered(ctx context.Context, accountID, productID string) (bool, error)
}

// Orders implements usecase.Orders over the order module's API. It is safe for concurrent use when its API is.
type Orders struct {
	api API
}

var _ usecase.Orders = (*Orders)(nil)

// NewOrders returns Orders that ask api.
func NewOrders(api API) *Orders {
	return &Orders{api: api}
}

// HasDelivered reports whether an order of the account with the product was delivered, or returns the API's error.
func (o *Orders) HasDelivered(ctx context.Context, accountID, productID string) (bool, error) {
	return o.api.HasDelivered(ctx, accountID, productID)
}
