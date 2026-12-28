package order

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

//go:generate go tool mockgen -source=api.go -destination=api_mock_test.go -package=order_test

// PayableReader is what API needs from the order use cases.
type PayableReader interface {
	// Payable returns what the account's order costs while it can be paid.
	Payable(ctx context.Context, accountID, orderID string) (contract.Payable, error)
}

// API is what other modules may call on the order module, each through a gateway of its own. It is safe for concurrent
// use.
type API struct {
	orders PayableReader
}

// NewAPI returns an API over orders.
func NewAPI(orders PayableReader) *API {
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
