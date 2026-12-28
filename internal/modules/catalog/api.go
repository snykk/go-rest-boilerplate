package catalog

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

//go:generate go tool mockgen -source=api.go -destination=api_mock_test.go -package=catalog_test

// ProductReader is what API needs from the product use cases.
type ProductReader interface {
	// ActiveProducts returns the active products among the given IDs with their current prices, never from a cache.
	ActiveProducts(ctx context.Context, ids []string) ([]usecase.ProductView, error)
	// ProductExists reports whether a product, active or not, has the given ID.
	ProductExists(ctx context.Context, id string) (bool, error)
}

// API is what other modules may call on the catalog module, each through a gateway of its own. It is safe for
// concurrent use.
type API struct {
	products ProductReader
}

// NewAPI returns an API over products.
func NewAPI(products ProductReader) *API {
	return &API{products: products}
}

// Products returns the active products among the given IDs by their ID, with their prices as the store holds them
// now, never as a cache keeps them. An ID with no active product is missing from the map. It returns the store's
// error when it fails.
func (a *API) Products(ctx context.Context, ids []string) (map[string]contract.Product, error) {
	views, err := a.products.ActiveProducts(ctx, ids)
	if err != nil {
		return nil, err
	}

	products := make(map[string]contract.Product, len(views))
	for _, view := range views {
		products[view.ID] = contract.Product{
			ID:       view.ID,
			SKU:      view.SKU,
			Name:     view.Name,
			Price:    view.Price,
			Currency: view.Currency,
		}
	}
	return products, nil
}

// Exists reports whether a product, active or not, has the given ID. It returns the store's error when it fails.
func (a *API) Exists(ctx context.Context, id string) (bool, error) {
	return a.products.ProductExists(ctx, id)
}
