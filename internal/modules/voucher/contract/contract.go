// Package contract is what the voucher module shares with other modules.
package contract

import (
	"errors"
	"time"
)

// The reasons a voucher is refused. Their messages are safe to return to clients.
var (
	// ErrNotFound reports that no voucher has the code.
	ErrNotFound = errors.New("no voucher has this code")
	// ErrNotApplicable reports a voucher outside its validity window or an order under its minimum.
	ErrNotApplicable = errors.New("the voucher does not apply to this order now")
	// ErrExhausted reports a voucher whose every use is taken.
	ErrExhausted = errors.New("the voucher has no use left")
	// ErrAccountLimit reports an account that has used the voucher as often as it may.
	ErrAccountLimit = errors.New("you have already used this voucher")
)

// Discount is what a voucher takes off an order, in the minor unit of the store's currency.
type Discount struct {
	// Code is the voucher's code as the store writes it.
	Code   string
	Amount int64
}

// HoldRequest asks to hold one use of a voucher for an order.
type HoldRequest struct {
	// Code is the voucher's code, in any case.
	Code      string
	AccountID string
	OrderID   string
	// Subtotal is the price of the order's lines, in the minor unit of the store's currency.
	Subtotal int64
	// ExpiresAt is when the use is given back unless the order was placed by then.
	ExpiresAt time.Time
}
