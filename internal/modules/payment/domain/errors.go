package domain

import "errors"

// Errors of the payment rules and of what a payment depends on. Their messages are written for API clients and are safe
// to return to them.
var (
	ErrOrderNotFound       = errors.New("order not found")
	ErrOrderNotPayable     = errors.New("the order can no longer be paid")
	ErrPaymentNotFound     = errors.New("the order has no payment")
	ErrIntentNotFound      = errors.New("the payment provider does not know the payment")
	ErrNotRefundable       = errors.New("the payment cannot be refunded")
	ErrRefundRefused       = errors.New("the payment provider refused the refund")
	ErrInvalidTransition   = errors.New("the payment can no longer change this way")
	ErrProviderUnavailable = errors.New("the payment provider cannot be reached now; try again")
)
