package usecase

import "context"

// ProductExists reports whether a product, active or not, has the given ID, or returns the store's error.
func (u *ProductUsecase) ProductExists(ctx context.Context, id string) (bool, error) {
	return u.products.Exists(ctx, id)
}
