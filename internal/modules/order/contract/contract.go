// Package contract is what the order module shares with other modules: the events it publishes and what its API
// returns.
package contract

import "errors"

// The errors of the module's API. Their messages are safe to return to clients.
var (
	// ErrNotFound reports that the account has no order with the given ID.
	ErrNotFound = errors.New("order not found")
	// ErrNotPayable reports an order that can no longer be paid: it was paid or cancelled, or its time ran out.
	ErrNotPayable = errors.New("the order can no longer be paid")
)

// Payable is what an order still to be paid costs, in the minor unit of Currency.
type Payable struct {
	Total    int64
	Currency string
}
