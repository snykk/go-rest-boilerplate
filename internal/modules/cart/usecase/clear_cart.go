package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
)

// ClearCart takes every product out of the account's cart. It returns the store's error when it fails.
func (u *CartUsecase) ClearCart(ctx context.Context, accountID string) error {
	_, err := u.carts.Update(ctx, accountID, func(cart *domain.Cart) error {
		cart.Clear(u.clock.Now())
		return nil
	})
	return err
}
