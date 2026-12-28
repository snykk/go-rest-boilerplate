package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// Product returns the active product with the given ID. It returns domain.ErrProductNotFound for an unknown ID and
// for a product that is not active, and the store's error when it fails.
func (u *ProductUsecase) Product(ctx context.Context, id string) (ProductView, error) {
	product, err := u.products.ByID(ctx, id)
	if err != nil {
		return ProductView{}, err
	}
	if !product.Active() {
		return ProductView{}, domain.ErrProductNotFound
	}
	return u.viewOf(product), nil
}
