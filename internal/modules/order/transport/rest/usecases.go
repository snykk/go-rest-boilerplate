// Package rest serves the order use cases as a JSON API, with RFC 9457 problems for errors.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the order use cases; *usecase.OrderUsecase satisfies it, and its methods name
// the domain errors each call returns.
type UseCases interface {
	// Preview returns what the account's cart costs now, with the discount of a voucher when a code is given.
	Preview(ctx context.Context, accountID, voucherCode string) (usecase.PreviewView, error)
	// Checkout turns the account's cart into a pending order.
	Checkout(ctx context.Context, input usecase.CheckoutInput) (usecase.OrderView, error)
	// GetOrder returns an order the caller may see.
	GetOrder(ctx context.Context, caller usecase.Caller, orderID string) (usecase.OrderView, error)
	// ListOrders returns a page of the orders the caller may see.
	ListOrders(ctx context.Context, caller usecase.Caller, input usecase.ListInput) (usecase.OrderPage, error)
	// CancelOrder cancels a pending order for the caller.
	CancelOrder(ctx context.Context, caller usecase.Caller, orderID string) (usecase.OrderView, error)
	// ShipOrder records that a paid order left the store.
	ShipOrder(ctx context.Context, orderID, tracking string) (usecase.OrderView, error)
	// DeliverOrder records that a shipped order reached its customer.
	DeliverOrder(ctx context.Context, orderID string) (usecase.OrderView, error)
}

var _ UseCases = (*usecase.OrderUsecase)(nil)
