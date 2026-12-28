// Package domain holds the carts of the store's customers and the rules they keep, whatever stores or serves them.
package domain

import (
	"slices"
	"time"
)

const (
	maxQuantity = 99
	maxLines    = 50
)

// Line is a product in a cart: how many units of it the customer wants, 1 or more, and when they first added it.
type Line struct {
	ProductID string
	Quantity  int
	AddedAt   time.Time
}

// Cart is what an account means to order: at most 50 products, each on one line. Its state changes only through its
// methods.
type Cart struct {
	accountID string
	lines     []Line
	updatedAt time.Time
}

// CartStored is the state of a cart as a store keeps it, with its lines in the order they were added.
type CartStored struct {
	AccountID string
	Lines     []Line
	UpdatedAt time.Time
}

// RestoreCart returns the cart a store kept as stored; one with no lines is an account's empty cart. It is for gateways
// that load stored carts: it does not check the rules again.
func RestoreCart(stored CartStored) *Cart {
	return &Cart{accountID: stored.AccountID, lines: slices.Clone(stored.Lines), updatedAt: stored.UpdatedAt}
}

// Stored returns the cart's state as a store keeps it, for a gateway that saves the cart.
func (c *Cart) Stored() CartStored {
	return CartStored{AccountID: c.accountID, Lines: c.Lines(), UpdatedAt: c.updatedAt}
}

// Lines returns the products in the cart, in the order they were added.
func (c *Cart) Lines() []Line { return slices.Clone(c.lines) }

// CheckQuantity returns ErrInvalidQuantity unless quantity is one a line can be set to: 0, which removes it, to 99.
func CheckQuantity(quantity int) error {
	if quantity < 0 || quantity > maxQuantity {
		return ErrInvalidQuantity
	}
	return nil
}

// Set puts quantity units of the product in the cart at now, in place of those it held; 0 removes the product. It
// returns ErrInvalidQuantity as CheckQuantity does, and ErrCartFull for a product that would be the 51st.
func (c *Cart) Set(productID string, quantity int, now time.Time) error {
	if err := CheckQuantity(quantity); err != nil {
		return err
	}

	at := c.index(productID)
	switch {
	case quantity == 0 && at >= 0:
		c.lines = slices.Delete(c.lines, at, at+1)
	case quantity == 0:
	case at >= 0:
		c.lines[at].Quantity = quantity
	case len(c.lines) == maxLines:
		return ErrCartFull
	default:
		c.lines = append(c.lines, Line{ProductID: productID, Quantity: quantity, AddedAt: now})
	}
	c.updatedAt = now
	return nil
}

// Take takes quantity units of the product, which were ordered at now, out of the cart, and the product with them when
// none are left. A product the cart does not hold changes nothing.
func (c *Cart) Take(productID string, quantity int, now time.Time) {
	at := c.index(productID)
	if at < 0 {
		return
	}
	c.lines[at].Quantity -= quantity
	if c.lines[at].Quantity <= 0 {
		c.lines = slices.Delete(c.lines, at, at+1)
	}
	c.updatedAt = now
}

// Clear takes every product out of the cart at now.
func (c *Cart) Clear(now time.Time) {
	c.lines, c.updatedAt = nil, now
}

func (c *Cart) index(productID string) int {
	return slices.IndexFunc(c.lines, func(line Line) bool { return line.ProductID == productID })
}
