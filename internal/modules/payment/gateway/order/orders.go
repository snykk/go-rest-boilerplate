// Package order tells the payment module what an order costs, by calling the order module's API: an anti-corruption
// layer that keeps that module's model out of this one.
package order

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

//go:generate go tool mockgen -source=orders.go -destination=orders_mock_test.go -package=order_test

// API is the part of the order module's API that Orders calls.
type API interface {
	// Payable returns what the account's order costs while it can be paid, contract.ErrNotFound or
	// contract.ErrNotPayable.
	Payable(ctx context.Context, accountID, orderID string) (contract.Payable, error)
}

// Orders implements usecase.Orders over the order module's API. It is safe for concurrent use when its API is.
type Orders struct {
	api API
}

var _ usecase.Orders = (*Orders)(nil)

// NewOrders returns Orders that call api.
func NewOrders(api API) *Orders {
	return &Orders{api: api}
}

// Due returns what the account's order costs. It returns domain.ErrOrderNotFound, domain.ErrOrderNotPayable, or the
// API's error.
func (o *Orders) Due(ctx context.Context, accountID, orderID string) (usecase.Due, error) {
	payable, err := o.api.Payable(ctx, accountID, orderID)
	switch {
	case errors.Is(err, contract.ErrNotFound):
		return usecase.Due{}, domain.ErrOrderNotFound
	case errors.Is(err, contract.ErrNotPayable):
		return usecase.Due{}, domain.ErrOrderNotPayable
	case err != nil:
		return usecase.Due{}, err
	}
	return usecase.Due{Amount: payable.Total, Currency: payable.Currency}, nil
}
