// Package contract is what the cart module shares with other modules.
package contract

// Item is a product in a cart and how many units of it the customer wants, 1 or more. Its price is for the catalog to
// say.
type Item struct {
	ProductID string
	Quantity  int
}
