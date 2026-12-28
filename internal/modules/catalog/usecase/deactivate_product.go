package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// DeactivateProduct takes the product with the given ID out of the catalog: it is neither listed nor returned, and
// UpdateProduct can bring it back. Doing it twice has the effect of doing it once. It returns
// domain.ErrProductNotFound for an unknown ID and the store's error when it fails.
func (u *ProductUsecase) DeactivateProduct(ctx context.Context, id string) error {
	_, err := u.products.Update(ctx, id, func(product *domain.Product) error {
		product.SetActive(false, u.clock.Now())
		return nil
	})
	return err
}
