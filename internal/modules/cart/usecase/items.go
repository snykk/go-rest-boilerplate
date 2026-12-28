package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
)

// Items returns the products in the account's cart, sold or not, in the order they were added. It returns the store's
// error when it fails.
func (u *CartUsecase) Items(ctx context.Context, accountID string) ([]contract.Item, error) {
	cart, err := u.carts.ByAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	lines := cart.Lines()
	items := make([]contract.Item, len(lines))
	for i, line := range lines {
		items[i] = contract.Item{ProductID: line.ProductID, Quantity: line.Quantity}
	}
	return items, nil
}
