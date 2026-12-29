// Package catalog tells the inventory module which products exist, by asking the catalog module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package catalog

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

// API is the part of the catalog module's API that Products asks.
type API interface {
	// Exists reports whether a product, active or not, has the given ID.
	Exists(ctx context.Context, id string) (bool, error)
}

// Products implements usecase.Products over the catalog module's API. It is safe for concurrent use when its API is.
type Products struct {
	api API
}

var _ usecase.Products = (*Products)(nil)

// NewProducts returns Products that ask api.
func NewProducts(api API) *Products {
	return &Products{api: api}
}

// Exists reports whether a product, active or not, has the given ID, or returns the API's error.
func (p *Products) Exists(ctx context.Context, productID string) (bool, error) {
	return p.api.Exists(ctx, productID)
}
