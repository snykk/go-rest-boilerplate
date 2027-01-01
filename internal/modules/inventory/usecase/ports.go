// Package usecase runs the inventory use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// StockRepository stores how many units of each product the store has.
type StockRepository interface {
	// ByProduct returns the stock of the product with the given ID, or domain.ErrProductNotFound when it was never
	// counted.
	ByProduct(ctx context.Context, productID string) (domain.Stock, error)
	// SetOnHand records that onHand units of the product are in the store, whatever was recorded before, keeps the
	// reserved ones, and returns the stock before and after. Concurrent changes of the product's stock wait for it.
	SetOnHand(ctx context.Context, productID string, onHand int) (domain.StockUpdate, error)
}

// Products tells which products exist; the catalog module does.
type Products interface {
	// Exists reports whether a product, active or not, has the given ID.
	Exists(ctx context.Context, productID string) (bool, error)
}

// ReservationRepository stores the reservations of orders and applies them to the stock.
type ReservationRepository interface {
	// Create stores a new reservation and reserves its items, all or none of them, however many reservations are
	// made at the same time. It returns a *contract.OutOfStockError when fewer units of a product are available, and
	// changes nothing when the order already has a reservation.
	Create(ctx context.Context, reservation *domain.Reservation) error
	// Update loads the order's reservation, applies change to it, and saves it with what the change does to the
	// stock (see domain.StockChangeBetween), as one step that concurrent updates of the same reservation wait for.
	// It returns the stock of each product it changed, and domain.ErrReservationNotFound when the order has no
	// reservation, or change's error, without saving anything.
	Update(
		ctx context.Context, orderID string, change func(reservation *domain.Reservation) error,
	) ([]domain.StockUpdate, error)
	// Expired returns the orders of at most limit held reservations whose expiry is not after now, oldest first.
	Expired(ctx context.Context, now time.Time, limit int) ([]string, error)
}

// Inbox remembers the events the module has handled.
type Inbox interface {
	// Seen records the event with the given ID and reports whether it was recorded before.
	Seen(ctx context.Context, eventID string) (bool, error)
}

// Events announces what happened to the stock to the modules that react to it.
type Events interface {
	// StockAvailable announces a product that became available.
	StockAvailable(ctx context.Context, event contract.StockAvailable) error
}

// UnitOfWork runs writes that succeed or fail together.
type UnitOfWork interface {
	// Do calls work with repositories that share one transaction. It commits when work returns nil, and rolls
	// back and returns work's error when it does not.
	Do(ctx context.Context, work func(repositories Repositories) error) error
}

// Repositories are the repositories of one unit of work.
type Repositories struct {
	Stock        StockRepository
	Reservations ReservationRepository
	Inbox        Inbox
	Events       Events
}

// Clock provides the current time.
type Clock interface {
	// Now returns the current time in UTC.
	Now() time.Time
}

// IDGenerator provides identifiers for new events.
type IDGenerator interface {
	// NewID returns an identifier no other call returns, in the form the store accepts as an ID.
	NewID() string
}
