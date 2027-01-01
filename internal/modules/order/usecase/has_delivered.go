package usecase

import "context"

// HasDelivered reports whether an order of the account with the product was delivered. It returns the store's error
// when it fails.
func (u *OrderUsecase) HasDelivered(ctx context.Context, accountID, productID string) (bool, error) {
	return u.deps.Orders.HasDelivered(ctx, accountID, productID)
}
