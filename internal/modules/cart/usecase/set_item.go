package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
)

// SetItem puts quantity units of the product in the account's cart, in place of those it held, and returns the cart;
// 0 removes the product, sold or not. It returns domain.ErrInvalidQuantity for a quantity other than 0 to 99,
// domain.ErrProductNotFound for a product the store does not sell, domain.ErrCartFull for one that would be the 51st,
// and the error of the store or of the catalog when one fails.
func (u *CartUsecase) SetItem(ctx context.Context, accountID, productID string, quantity int) (CartView, error) {
	if err := domain.CheckQuantity(quantity); err != nil {
		return CartView{}, err
	}
	if quantity > 0 {
		sold, err := u.products.Active(ctx, []string{productID})
		if err != nil {
			return CartView{}, err
		}
		if _, ok := sold[productID]; !ok {
			return CartView{}, domain.ErrProductNotFound
		}
	}

	cart, err := u.carts.Update(ctx, accountID, func(cart *domain.Cart) error {
		return cart.Set(productID, quantity, u.clock.Now())
	})
	if err != nil {
		return CartView{}, err
	}
	return u.price(ctx, cart)
}
