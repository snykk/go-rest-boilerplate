// Package usecase runs the cart use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// CartRepository stores the cart of each account.
type CartRepository interface {
	// ByAccount returns the account's cart, an empty one when it has none.
	ByAccount(ctx context.Context, accountID string) (*domain.Cart, error)
	// Update loads the account's cart, or an empty one, applies change to it, saves it and returns it, as one step
	// that concurrent updates of the same cart wait for. It returns change's error without saving anything.
	Update(ctx context.Context, accountID string, change func(cart *domain.Cart) error) (*domain.Cart, error)
	// RemoveStale removes at most limit carts last changed at before or earlier, oldest first, with what is in them, and
	// returns how many it removed. It passes over a cart that is being changed.
	RemoveStale(ctx context.Context, before time.Time, limit int) (int, error)
}

// Product is a product as the catalog has it now. Price is in the minor unit of Currency.
type Product struct {
	Name     string
	Price    int64
	Currency string
}

// Products tells what the store sells.
type Products interface {
	// Active returns the products among the given IDs that the store sells now, by their ID.
	Active(ctx context.Context, productIDs []string) (map[string]Product, error)
}

// Inbox remembers the events the module has handled.
type Inbox interface {
	// Seen records the event with the given ID and reports whether it was recorded before.
	Seen(ctx context.Context, eventID string) (bool, error)
}

// UnitOfWork runs writes that succeed or fail together.
type UnitOfWork interface {
	// Do calls work with repositories that share one transaction. It commits when work returns nil, and rolls
	// back and returns work's error when it does not.
	Do(ctx context.Context, work func(repositories Repositories) error) error
}

// Repositories are the repositories of one unit of work.
type Repositories struct {
	Carts CartRepository
	Inbox Inbox
}

// Clock provides the current time.
type Clock interface {
	// Now returns the current time in UTC, at the precision the store keeps, so a stored time reads back equal.
	Now() time.Time
}
