package inventory

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

//go:generate go tool mockgen -source=api.go -destination=api_mock_test.go -package=inventory_test

// Reserver is what API needs from the reservation use cases.
type Reserver interface {
	// Reserve holds items for the order until expiresAt, all or none of them.
	Reserve(ctx context.Context, orderID string, items []domain.Item, expiresAt time.Time) error
	// Release gives back what an order that was never placed holds.
	Release(ctx context.Context, orderID string) error
}

// API is what other modules may call on the inventory module, each through a gateway of its own. It is safe for
// concurrent use.
type API struct {
	reservations Reserver
}

// NewAPI returns an API over reservations.
func NewAPI(reservations Reserver) *API {
	return &API{reservations: reservations}
}

// Reserve holds items for the order with the given ID, a UUID, all or none of them. Once expiresAt has passed they are
// given back, unless the order was placed by then. Calling it again for the same order changes nothing. It returns a
// *contract.OutOfStockError naming the products that lack stock, and an error for no item or a quantity under 1.
func (a *API) Reserve(ctx context.Context, orderID string, items []contract.Item, expiresAt time.Time) error {
	reserved := make([]domain.Item, len(items))
	for i, item := range items {
		reserved[i] = domain.Item(item)
	}
	return a.reservations.Reserve(ctx, orderID, reserved, expiresAt)
}

// Release gives back what the order holds when it was never placed, for a checkout that failed after Reserve. An order
// that was placed keeps its stock, and one that holds none is left alone.
func (a *API) Release(ctx context.Context, orderID string) error {
	return a.reservations.Release(ctx, orderID)
}
