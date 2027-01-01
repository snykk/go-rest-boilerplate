// Package rest serves the alerts of the notification module as a JSON API, with RFC 9457 problems for errors.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the notification use cases; *usecase.NotificationUsecase satisfies it, and
// its methods name the domain errors each call returns.
type UseCases interface {
	// Subscribe has the account emailed once the product is available again.
	Subscribe(ctx context.Context, accountID, productID string) error
	// Unsubscribe removes the account's alert for the product, if it has one.
	Unsubscribe(ctx context.Context, accountID, productID string) error
}

var _ UseCases = (*usecase.NotificationUsecase)(nil)
