package usecase

import "context"

// GetCart returns the account's cart at the catalog's prices now. It returns the error of the store or of the catalog
// when one fails.
func (u *CartUsecase) GetCart(ctx context.Context, accountID string) (CartView, error) {
	cart, err := u.carts.ByAccount(ctx, accountID)
	if err != nil {
		return CartView{}, err
	}
	return u.price(ctx, cart)
}
