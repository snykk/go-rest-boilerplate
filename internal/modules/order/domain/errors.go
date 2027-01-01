package domain

import (
	"errors"
	"strings"
)

// Errors of the order rules and of what a checkout depends on. Their messages are written for API clients and are safe
// to return to them.
var (
	ErrOrderNotFound        = errors.New("order not found")
	ErrInvalidOrder         = errors.New("an order needs lines of 1 unit or more and a discount within its subtotal")
	ErrInvalidTransition    = errors.New("an order in this state cannot change this way")
	ErrInvalidTracking      = errors.New("the tracking must have 1 to 100 characters")
	ErrCartEmpty            = errors.New("the cart is empty")
	ErrAddressNotFound      = errors.New("no address of the account has this ID")
	ErrVoucherNotFound      = errors.New("no voucher has this code")
	ErrVoucherNotApplicable = errors.New("the voucher does not apply to this order now")
	ErrVoucherExhausted     = errors.New("the voucher has no use left")
	ErrVoucherAlreadyUsed   = errors.New("the voucher was already used as often as it may be")
)

// ProductUnavailableError reports the products of a cart that the store no longer sells.
type ProductUnavailableError struct {
	ProductIDs []string
}

// Error names the products.
func (e *ProductUnavailableError) Error() string {
	return "no longer sold: " + strings.Join(e.ProductIDs, ", ")
}

// OutOfStockError reports the products of a cart that lack the units it asks for.
type OutOfStockError struct {
	ProductIDs []string
}

// Error names the products.
func (e *OutOfStockError) Error() string {
	return "out of stock: " + strings.Join(e.ProductIDs, ", ")
}
