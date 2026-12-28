// Package catalog tells the notification module what the products of an order are called, by asking the catalog
// module's API: an anti-corruption layer that keeps that module's model out of this one.
package catalog

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

//go:generate go tool mockgen -source=products.go -destination=products_mock_test.go -package=catalog_test

// API is the part of the catalog module's API that Products asks.
type API interface {
	// Products returns the active products among the given IDs by their ID.
	Products(ctx context.Context, ids []string) (map[string]contract.Product, error)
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

// Names returns the names of the products among the given IDs that the store sells now, by their ID, or the API's
// error.
func (p *Products) Names(ctx context.Context, productIDs []string) (map[string]string, error) {
	found, err := p.api.Products(ctx, productIDs)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(found))
	for productID, product := range found {
		names[productID] = product.Name
	}
	return names, nil
}
