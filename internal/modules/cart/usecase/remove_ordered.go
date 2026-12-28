package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
)

// OrderPlaced is the event that an account ordered items.
type OrderPlaced struct {
	// ID identifies the event: handled again, it changes nothing.
	ID        string
	AccountID string
	Items     []contract.Item
}

// RemoveOrdered takes the ordered units out of the account's cart once, however often the event comes. What the
// customer added after the order stays. It returns the store's error when it fails.
func (u *CartUsecase) RemoveOrdered(ctx context.Context, event OrderPlaced) error {
	return u.unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, event.ID)
		if err != nil || seen {
			return err
		}

		now := u.clock.Now()
		_, err = repositories.Carts.Update(ctx, event.AccountID, func(cart *domain.Cart) error {
			for _, item := range event.Items {
				cart.Take(item.ProductID, item.Quantity, now)
			}
			return nil
		})
		return err
	})
}
