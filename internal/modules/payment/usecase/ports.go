// Package usecase runs the payment use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// PaymentRepository stores payments.
type PaymentRepository interface {
	// Open stores a new payment unless its order has one that has not failed, however many are opened at the same time,
	// and returns the payment the order now has.
	Open(ctx context.Context, payment *domain.Payment) (*domain.Payment, error)
	// ByID returns the payment with the given ID, or domain.ErrPaymentNotFound.
	ByID(ctx context.Context, id string) (*domain.Payment, error)
	// ByIntent returns the payment with the provider's intent ID, or domain.ErrPaymentNotFound.
	ByIntent(ctx context.Context, intentID string) (*domain.Payment, error)
	// ByOrder returns the payments of the order that the account made, or everyone's when accountID is empty, newest
	// first.
	ByOrder(ctx context.Context, orderID, accountID string) ([]domain.Payment, error)
	// Unsettled returns the IDs of at most limit processing payments the provider is to be asked about at now, the
	// longest due first.
	Unsettled(ctx context.Context, now time.Time, limit int) ([]string, error)
	// Update loads the payment, applies change to it, saves it and returns it, as one step that concurrent updates of
	// the same payment wait for. It returns domain.ErrPaymentNotFound, and change's error without saving anything.
	Update(ctx context.Context, id string, change func(payment *domain.Payment) error) (*domain.Payment, error)
}

// RefundRepository stores the refunds of payments.
type RefundRepository interface {
	// Open stores a new refund unless its payment has one, however many are opened at the same time, and returns the
	// refund the payment now has.
	Open(ctx context.Context, refund *domain.Refund) (*domain.Refund, error)
	// ByOrder returns the refunds of the order's payments.
	ByOrder(ctx context.Context, orderID string) ([]domain.Refund, error)
	// Update loads the refund, applies change to it, saves it and returns it, as one step that concurrent updates of
	// the same refund wait for. It returns change's error without saving anything.
	Update(ctx context.Context, id string, change func(refund *domain.Refund) error) (*domain.Refund, error)
}

// WebhookEvents remembers the provider's events the module has handled.
type WebhookEvents interface {
	// Seen records the event with the provider's ID and reports whether it was recorded before.
	Seen(ctx context.Context, eventID string) (bool, error)
}

// Events announces what became of payments to the other modules. An event is published only if the unit of work it is
// part of commits.
type Events interface {
	// Succeeded announces a payment that was paid.
	Succeeded(ctx context.Context, event contract.PaymentSucceeded) error
	// Failed announces a payment that failed.
	Failed(ctx context.Context, event contract.PaymentFailed) error
	// RefundSucceeded announces a payment whose money went back.
	RefundSucceeded(ctx context.Context, event contract.RefundSucceeded) error
	// RefundFailed announces a refund that was given up.
	RefundFailed(ctx context.Context, event contract.RefundFailed) error
}

// UnitOfWork runs writes that succeed or fail together.
type UnitOfWork interface {
	// Do calls work with repositories that share one transaction. It commits when work returns nil, and rolls
	// back and returns work's error when it does not.
	Do(ctx context.Context, work func(repositories Repositories) error) error
}

// Repositories are the repositories of one unit of work.
type Repositories struct {
	Payments      PaymentRepository
	Refunds       RefundRepository
	WebhookEvents WebhookEvents
	Events        Events
}

// Due is what an order costs, in the minor unit of Currency.
type Due struct {
	Amount   int64
	Currency string
}

// Orders tells what is to be paid.
type Orders interface {
	// Due returns what the account's order costs while it can be paid, domain.ErrOrderNotFound or
	// domain.ErrOrderNotPayable.
	Due(ctx context.Context, accountID, orderID string) (Due, error)
}

// IntentRequest asks the provider to take a payment.
type IntentRequest struct {
	PaymentID string
	Amount    int64
	Currency  string
}

// Intent is a payment as the provider knows it.
type Intent struct {
	ID string
	// ConfirmURL is where the buyer confirms it.
	ConfirmURL string
}

// IntentOutcome is what became of a payment at the provider.
type IntentOutcome struct {
	// Settled reports that the payment was paid or failed; it is false while the buyer has not confirmed it.
	Settled bool
	Paid    bool
	// FailureReason is why a settled payment that was not paid failed.
	FailureReason string
}

// RefundRequest asks the provider to give money of a paid intent back.
type RefundRequest struct {
	RefundID string
	IntentID string
	Amount   int64
}

// Provider is the payment provider.
type Provider interface {
	// CreateIntent makes the provider ready to take the payment. Again for the same payment, it returns the same
	// intent. It returns domain.ErrProviderUnavailable when the provider cannot be reached or cannot answer now.
	CreateIntent(ctx context.Context, request IntentRequest) (Intent, error)
	// Intent returns what became of the payment with the provider's intent ID. It returns domain.ErrIntentNotFound when
	// the provider does not know it, and domain.ErrProviderUnavailable as CreateIntent does.
	Intent(ctx context.Context, intentID string) (IntentOutcome, error)
	// Refund gives the money back and returns the provider's name for the refund. Again for the same refund, it gives
	// nothing back twice and returns the same name. It returns domain.ErrRefundRefused when the provider does not make
	// it, and domain.ErrProviderUnavailable as CreateIntent does.
	Refund(ctx context.Context, request RefundRequest) (providerID string, err error)
}

// Clock provides the current time.
type Clock interface {
	// Now returns the current time in UTC, at the precision the store keeps, so a stored time reads back equal.
	Now() time.Time
}

// IDGenerator provides identifiers for new payments and events.
type IDGenerator interface {
	// NewID returns an identifier no other call returns, in the form the store accepts as an ID.
	NewID() string
}
