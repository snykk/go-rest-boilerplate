// Package catalog tells the order module what the store sells and at what price, by asking the catalog module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package catalog

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

//go:generate go tool mockgen -source=products.go -destination=products_mock_test.go -package=catalog_test

// API is the part of the catalog module's API that Products asks.
type API interface {
	// Products returns the active products among the given IDs by their ID, with their current prices.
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

// Active returns the products among the given IDs that the store sells now, by their ID, or the API's error.
func (p *Products) Active(ctx context.Context, productIDs []string) (map[string]usecase.Product, error) {
	found, err := p.api.Products(ctx, productIDs)
	if err != nil {
		return nil, err
	}
	products := make(map[string]usecase.Product, len(found))
	for productID, product := range found {
		products[productID] = usecase.Product{Name: product.Name, Price: product.Price, Currency: product.Currency}
	}
	return products, nil
}
