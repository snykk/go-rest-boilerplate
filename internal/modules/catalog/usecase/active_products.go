package usecase

import "context"

// ActiveProducts returns the active products among the given IDs with their current prices, never from a cache. It
// skips an ID of no active product, and returns the store's error when it fails.
func (u *ProductUsecase) ActiveProducts(ctx context.Context, ids []string) ([]ProductView, error) {
	products, err := u.products.ActiveByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return u.viewsOf(products), nil
}
