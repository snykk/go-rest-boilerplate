// Package usecase runs the catalog use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// ProductRepository stores products, active or not.
type ProductRepository interface {
	// Create stores a new product. It returns domain.ErrSKUTaken when another product has the same SKU and
	// domain.ErrUnknownCategory when no category has its CategoryID.
	Create(ctx context.Context, product *domain.Product) error
	// ByID returns the product with the given ID, or domain.ErrProductNotFound. It may be as old as the time a
	// cache keeps it.
	ByID(ctx context.Context, id string) (*domain.Product, error)
	// ActiveByIDs returns the active products among the given IDs, in no order, as the store holds them now. It
	// skips an ID of no product.
	ActiveByIDs(ctx context.Context, ids []string) ([]domain.Product, error)
	// Exists reports whether a product, active or not, has the given ID.
	Exists(ctx context.Context, id string) (bool, error)
	// List returns the page of active products query selects and the number of all matches. It may be as old as
	// the time a cache keeps it.
	List(ctx context.Context, query ProductQuery) (products []domain.Product, total int, err error)
	// Update loads the product with the given ID, applies change to it and saves it, as one step that concurrent
	// updates of the same product wait for, and returns the saved product. It returns domain.ErrProductNotFound for
	// an unknown ID, change's error without saving anything, and the errors of Create.
	Update(ctx context.Context, id string, change func(product *domain.Product) error) (*domain.Product, error)
}

// ProductSort is the order of a list of products.
type ProductSort string

// The orders a list may ask for.
const (
	SortNewest ProductSort = "newest"
	SortName   ProductSort = "name"
	SortPrice  ProductSort = "price"
)

// ProductQuery selects a page of active products. A zero CategoryID, MinPrice, MaxPrice or Text filters nothing;
// Text matches a part of the name in any case.
type ProductQuery struct {
	CategoryID string
	MinPrice   int64
	MaxPrice   int64
	Text       string
	Sort       ProductSort
	Limit      int
	Offset     int
}

// CategoryRepository stores the tree of categories. Changes to a parent and to its children apply one after the
// other, so the tree never grows past one level.
type CategoryRepository interface {
	// List returns every category, ordered by name.
	List(ctx context.Context) ([]domain.Category, error)
	// Create stores a new category. It returns domain.ErrCategoryNameTaken when a category with the same parent has
	// the same name in any case, and domain.ErrInvalidParent when its parent does not exist or has a parent.
	Create(ctx context.Context, category *domain.Category) error
	// Update loads the category with the given ID, applies change to it and saves it, as one step that concurrent
	// changes of the same category wait for, and returns the saved category. It returns domain.ErrCategoryNotFound
	// when there is none, change's error without saving anything, and the errors of Create; a category that has
	// children is refused a parent with domain.ErrInvalidParent.
	Update(ctx context.Context, id string, change func(category *domain.Category) error) (*domain.Category, error)
	// Delete removes the category with the given ID. It returns domain.ErrCategoryNotFound when there is none, and
	// domain.ErrCategoryNotEmpty when it still has products or children.
	Delete(ctx context.Context, id string) error
}

// Clock provides the current time.
type Clock interface {
	// Now returns the current time in UTC, at the precision the store keeps, so a stored time reads back equal.
	Now() time.Time
}

// IDGenerator provides identifiers for new products and categories.
type IDGenerator interface {
	// NewID returns an identifier no other call returns, in the form the store accepts as an ID.
	NewID() string
}
