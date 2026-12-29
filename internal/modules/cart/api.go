package cart

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
)

//go:generate go tool mockgen -source=api.go -destination=api_mock_test.go -package=cart_test

// ItemReader is what API needs from the cart use cases.
type ItemReader interface {
	// Items returns the products in the account's cart, sold or not, in the order they were added.
	Items(ctx context.Context, accountID string) ([]contract.Item, error)
}

// API is what other modules may call on the cart module, each through a gateway of its own. It is safe for concurrent
// use.
type API struct {
	carts ItemReader
}

// NewAPI returns an API over carts.
func NewAPI(carts ItemReader) *API {
	return &API{carts: carts}
}

// Items returns the products in the cart of the account, whose ID is a UUID, in the order they were added, none when it
// is empty. A product may no longer be sold: that is for the catalog to say. It returns the store's error when it
// fails.
func (a *API) Items(ctx context.Context, accountID string) ([]contract.Item, error) {
	return a.carts.Items(ctx, accountID)
}
