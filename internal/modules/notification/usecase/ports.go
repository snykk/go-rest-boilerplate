// Package usecase runs the notification use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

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
	// OrderShipment tells the customer that their order is on its way, and how to follow it.
	OrderShipment(ctx context.Context, customer domain.Customer, order domain.ShippedOrder) error
	// OrderDelivery tells the customer that their order was delivered.
	OrderDelivery(ctx context.Context, customer domain.Customer, order domain.DeliveredOrder) error
	// OrderRefund tells the customer that the money of their cancelled order went back.
	OrderRefund(ctx context.Context, customer domain.Customer, order domain.RefundedOrder) error
	// BackInStock tells the customer that the product called product, which they asked about, is available again.
	BackInStock(ctx context.Context, customer domain.Customer, product string) error
}

// Inbox remembers the events whose emails were sent.
type Inbox interface {
	// Handled reports whether the event with the given ID was recorded.
	Handled(ctx context.Context, eventID string) (bool, error)
	// Record records the event. Recording it again changes nothing.
	Record(ctx context.Context, eventID string) error
}

// AlertRepository stores the alerts of customers, one of each account for each product.
type AlertRepository interface {
	// Create stores a new alert. It changes nothing when the account already has one for the product.
	Create(ctx context.Context, alert domain.Alert) error
	// Delete removes the account's alert for the product, if it has one.
	Delete(ctx context.Context, accountID, productID string) error
	// MarkDue makes the product's alerts due that are not yet and were created at availableAt or before.
	MarkDue(ctx context.Context, productID string, availableAt time.Time) error
	// Claim returns at most limit alerts that are due at now, the longest due first, and makes them due again at
	// retryAt. No two calls return the same alert before then.
	Claim(ctx context.Context, now, retryAt time.Time, limit int) ([]domain.Alert, error)
}

// Clock provides the current time.
type Clock interface {
	// Now returns the current time in UTC.
	Now() time.Time
}
