// Package cart tells the order module what a customer means to order, by asking the cart module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package cart

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

//go:generate go tool mockgen -source=carts.go -destination=carts_mock_test.go -package=cart_test

// API is the part of the cart module's API that Carts asks.
type API interface {
	// Items returns the products in the account's cart, none when it is empty.
	Items(ctx context.Context, accountID string) ([]contract.Item, error)
}

// Carts implements usecase.Carts over the cart module's API. It is safe for concurrent use when its API is.
type Carts struct {
	api API
}

var _ usecase.Carts = (*Carts)(nil)

// NewCarts returns Carts that ask api.
func NewCarts(api API) *Carts {
	return &Carts{api: api}
}

// Items returns the products in the account's cart, none when it is empty, or the API's error.
func (c *Carts) Items(ctx context.Context, accountID string) ([]usecase.Item, error) {
	held, err := c.api.Items(ctx, accountID)
	if err != nil {
		return nil, err
	}
	items := make([]usecase.Item, len(held))
	for i, item := range held {
		items[i] = usecase.Item(item)
	}
	return items, nil
}
