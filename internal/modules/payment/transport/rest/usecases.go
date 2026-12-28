// Package rest serves the payment use cases as a JSON API, with RFC 9457 problems for errors, and takes the payment
// provider's webhooks.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the payment use cases; *usecase.PaymentUsecase satisfies it, and its methods
// name the domain errors each call returns.
type UseCases interface {
	// StartPayment returns the payment with which the account can pay its order.
	StartPayment(ctx context.Context, accountID, orderID string) (usecase.PaymentView, error)
	// ListPayments returns the payments of an order that the caller may see.
	ListPayments(ctx context.Context, caller usecase.Caller, orderID string) ([]usecase.PaymentView, error)
	// SettlePayment settles a payment as the provider says and reports whether it did.
	SettlePayment(ctx context.Context, settlement usecase.Settlement) (bool, error)
}

var _ UseCases = (*usecase.PaymentUsecase)(nil)
