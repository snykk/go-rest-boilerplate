// Package usecase runs the notification use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// Customers tells whom an account belongs to.
type Customers interface {
	// Customer returns the customer of the account, or domain.ErrCustomerNotFound.
	Customer(ctx context.Context, accountID string) (domain.Customer, error)
}

// Products tells what the products of the store are called.
type Products interface {
	// Names returns the names of the products among the given IDs that the store sells now, by their ID.
	Names(ctx context.Context, productIDs []string) (map[string]string, error)
}

// Mail sends emails to customers, and returns once the mail server has taken them.
type Mail interface {
	// OrderConfirmation tells the customer that their order is paid.
	OrderConfirmation(ctx context.Context, customer domain.Customer, order domain.PaidOrder) error
	// OrderCancellation tells the customer that their order was cancelled, and why.
	OrderCancellation(ctx context.Context, customer domain.Customer, order domain.CancelledOrder) error
}

// Inbox remembers the events whose emails were sent.
type Inbox interface {
	// Handled reports whether the event with the given ID was recorded.
	Handled(ctx context.Context, eventID string) (bool, error)
	// Record records the event. Recording it again changes nothing.
	Record(ctx context.Context, eventID string) error
}
