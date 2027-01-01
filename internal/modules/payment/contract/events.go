// Package contract is what the payment module shares with other modules: the events it publishes.
package contract

import "time"

// Stream is the stream that carries the module's events.
const Stream = "events.payment"

// The types of the module's events, as the stream names them. The payload of each is the struct of the same name, as
// JSON.
const (
	TypePaymentSucceeded = "payment.succeeded"
	TypePaymentFailed    = "payment.failed"
	TypeRefundSucceeded  = "payment.refund_succeeded"
	TypeRefundFailed     = "payment.refund_failed"
)

// The reasons a refund is given up for.
const (
	// FailureProviderUnavailable is that of a provider that could not be reached for as long as the refund was tried.
	FailureProviderUnavailable = "provider_unavailable"
	// FailureRefused is that of a refund the provider does not make, or that asks for what was not paid.
	FailureRefused = "refused"
	// FailureError is that of any other failure, which the logs tell.
	FailureError = "error"
)

// PaymentSucceeded announces that an order was paid. Amount is in the minor unit of Currency.
type PaymentSucceeded struct {
	EventID   string    `json:"event_id"`
	PaymentID string    `json:"payment_id"`
	OrderID   string    `json:"order_id"`
	At        time.Time `json:"at"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
}

// PaymentFailed announces that a payment of an order failed; the order can be paid again while its time lasts.
type PaymentFailed struct {
	EventID   string    `json:"event_id"`
	PaymentID string    `json:"payment_id"`
	OrderID   string    `json:"order_id"`
	At        time.Time `json:"at"`
	// Reason is the provider's, such as card_declined.
	Reason string `json:"reason"`
}

// RefundSucceeded announces that the money of a payment went back to the buyer. Amount is in the minor unit of Currency.
type RefundSucceeded struct {
	EventID   string    `json:"event_id"`
	RefundID  string    `json:"refund_id"`
	PaymentID string    `json:"payment_id"`
	OrderID   string    `json:"order_id"`
	At        time.Time `json:"at"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
}

// RefundFailed announces a refund that was given up, for staff to look at. Tried again, it may still succeed, which
// RefundSucceeded then announces. Amount is in the minor unit of Currency.
type RefundFailed struct {
	EventID   string    `json:"event_id"`
	RefundID  string    `json:"refund_id"`
	PaymentID string    `json:"payment_id"`
	OrderID   string    `json:"order_id"`
	At        time.Time `json:"at"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	// Reason is one of the Failure constants.
	Reason string `json:"reason"`
}
