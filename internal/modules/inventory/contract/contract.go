// Package contract is what the inventory module shares with other modules: the items of a reservation, its refusal, and
// the events the module publishes.
package contract

import "strings"

// Item is a quantity of one product.
type Item struct {
	ProductID string
	Quantity  int
}

// OutOfStockError reports a reservation refused because fewer units than it asks for are available of the products
// it names. Callers find it with errors.As.
type OutOfStockError struct {
	// ProductIDs are the products that lack stock, in order.
	ProductIDs []string
}

// Error names the products.
func (e *OutOfStockError) Error() string {
	return "out of stock: " + strings.Join(e.ProductIDs, ", ")
}
