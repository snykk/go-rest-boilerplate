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
