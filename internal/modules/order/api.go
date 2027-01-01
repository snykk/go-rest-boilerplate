package order

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

//go:generate go tool mockgen -source=api.go -destination=api_mock_test.go -package=order_test

// OrderReader is what API needs from the order use cases.
type OrderReader interface {
	// Payable returns what the account's order costs while it can be paid.
	Payable(ctx context.Context, accountID, orderID string) (contract.Payable, error)
	// HasDelivered reports whether an order of the account with the product was delivered.
	HasDelivered(ctx context.Context, accountID, productID string) (bool, error)
}

// API is what other modules may call on the order module, each through a gateway of its own. It is safe for concurrent
// use.
type API struct {
	orders OrderReader
}

// NewAPI returns an API over orders.
func NewAPI(orders OrderReader) *API {
	return &API{orders: orders}
}

// Payable returns what the order of the account costs, both given by UUID, while it can be paid. It returns
// contract.ErrNotFound for an unknown order and for another account's, contract.ErrNotPayable for one that was paid or
// cancelled or whose time ran out, and the store's error when it fails.
func (a *API) Payable(ctx context.Context, accountID, orderID string) (contract.Payable, error) {
	payable, err := a.orders.Payable(ctx, accountID, orderID)
	if errors.Is(err, domain.ErrOrderNotFound) {
		return contract.Payable{}, contract.ErrNotFound
	}
	return payable, err
}

// HasDelivered reports whether an order of the account with the product, both given by UUID, was delivered. It returns
// the store's error when it fails.
func (a *API) HasDelivered(ctx context.Context, accountID, productID string) (bool, error) {
	return a.orders.HasDelivered(ctx, accountID, productID)
}
