// Package domain holds the products and categories of the catalog and the rules they keep, whatever stores or
// serves them.
package domain

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxNameLen         = 200
	maxDescriptionLen  = 5000
	maxCategoryNameLen = 100
	maxPrice           = 1_000_000_000_000
)

var skuPattern = regexp.MustCompile(`^[A-Z0-9-]{1,64}$`)

// Product is one product of the store. It is deactivated, never deleted, so an order can always name it. Its state
// changes only through NewProduct and its methods, so a product in memory always keeps their rules.
type Product struct {
	id        string
	details   ProductDetails
	active    bool
	createdAt time.Time
	updatedAt time.Time
}

// ProductDetails are the parts of a product that staff write. Price is in the minor unit of the store's currency.
type ProductDetails struct {
	SKU         string
	Name        string
	Description string
	CategoryID  string
	Price       int64
}

// ProductStored is the state of a product as a store keeps it, for RestoreProduct and for a store saving one.
type ProductStored struct {
	ID        string
	Details   ProductDetails
	Active    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewProduct returns an active product created at now, with the text of details trimmed. It returns ErrInvalidSKU
// unless the SKU is 1 to 64 characters of A-Z, 0-9 and "-", ErrInvalidName unless the name is 1 to 200 characters on
// one line, ErrInvalidDescription unless the description is at most 5000 characters with no control character but line
// breaks and tabs, and ErrInvalidPrice unless the price is from 1 to 1,000,000,000,000. Whether the category exists is
// for the store to say.
func NewProduct(id string, details ProductDetails, now time.Time) (*Product, error) {
	product := &Product{id: id, active: true, createdAt: now}
	if err := product.Change(details, now); err != nil {
		return nil, err
	}
	return product, nil
}

// RestoreProduct returns the product a store kept as stored. It is for gateways that load stored products, not a way
// to create one: it does not check the rules again.
func RestoreProduct(stored ProductStored) *Product {
	return &Product{
		id:        stored.ID,
		details:   stored.Details,
		active:    stored.Active,
		createdAt: stored.CreatedAt,
		updatedAt: stored.UpdatedAt,
	}
}

// Stored returns the product's state as a store keeps it, for a gateway that saves the product.
func (p *Product) Stored() ProductStored {
	return ProductStored{
		ID:        p.id,
		Details:   p.details,
		Active:    p.active,
		CreatedAt: p.createdAt,
		UpdatedAt: p.updatedAt,
	}
}

// ID returns the product's identifier.
func (p *Product) ID() string { return p.id }

// Details returns the parts of the product.
func (p *Product) Details() ProductDetails { return p.details }

// Active reports whether the product is in the catalog.
func (p *Product) Active() bool { return p.active }

// CreatedAt returns when the product was created.
func (p *Product) CreatedAt() time.Time { return p.createdAt }

// UpdatedAt returns when the product last changed.
func (p *Product) UpdatedAt() time.Time { return p.updatedAt }

// Change replaces every part of the product at now. It returns the errors of NewProduct, with nothing changed.
func (p *Product) Change(details ProductDetails, now time.Time) error {
	details.SKU = strings.TrimSpace(details.SKU)
	details.Name = strings.TrimSpace(details.Name)
	details.Description = strings.TrimSpace(details.Description)
	switch {
	case !skuPattern.MatchString(details.SKU):
		return ErrInvalidSKU
	case !validLine(details.Name, maxNameLen):
		return ErrInvalidName
	case !validText(details.Description, maxDescriptionLen):
		return ErrInvalidDescription
	case details.Price < 1 || details.Price > maxPrice:
		return ErrInvalidPrice
	}

	p.details, p.updatedAt = details, now
	return nil
}

// SetActive puts the product in the catalog or takes it out at now. A product that is already so stays as it is.
func (p *Product) SetActive(active bool, now time.Time) {
	if p.active == active {
		return
	}
	p.active, p.updatedAt = active, now
}

// validLine reports whether text is valid UTF-8 of 1 to longest characters, none of them a control character.
func validLine(text string, longest int) bool {
	return text != "" && utf8.ValidString(text) && utf8.RuneCountInString(text) <= longest &&
		!strings.ContainsFunc(text, unicode.IsControl)
}

// validText reports whether text is valid UTF-8 of at most longest characters with no control character but line
// breaks and tabs.
func validText(text string, longest int) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= longest &&
		!strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && !strings.ContainsRune("\r\n\t", r) })
}
