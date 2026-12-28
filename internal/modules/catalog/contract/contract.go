// Package contract is what other modules may know of the catalog module: the view of a product its API returns. It uses
// the standard library only, so depending on it ties no module to this one's insides.
package contract

// Product is a product the store sells, as other modules see it. Price is in the minor unit of Currency, the store's
// one currency.
type Product struct {
	ID       string
	SKU      string
	Name     string
	Price    int64
	Currency string
}
