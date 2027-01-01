// Package domain holds the stock of the store's products and the reservations orders make on it, with the rules they
// keep, whatever stores or serves them.
package domain

const maxOnHand = 1_000_000

// Stock is how many units of a product the store has. A product with none ever counted has the zero quantities.
type Stock struct {
	ProductID string
	// OnHand is the number of units in the store, the reserved ones included. It is below 0 when more were sold
	// than counted.
	OnHand int
	// Reserved is the number of units held for orders that are not paid yet.
	Reserved int
}

// Available returns the number of units an order may still reserve: 0 when a count found fewer than are reserved.
func (s Stock) Available() int {
	return max(0, s.OnHand-s.Reserved)
}

// StockUpdate is the stock of one product before and after a change.
type StockUpdate struct {
	Before Stock
	After  Stock
}

// BecameAvailable reports whether the change took the product from no available unit to at least one.
func (u StockUpdate) BecameAvailable() bool {
	return u.Before.Available() == 0 && u.After.Available() > 0
}

// CheckOnHand returns ErrInvalidOnHand unless a count of onHand units is from 0 to 1,000,000.
func CheckOnHand(onHand int) error {
	if onHand < 0 || onHand > maxOnHand {
		return ErrInvalidOnHand
	}
	return nil
}
