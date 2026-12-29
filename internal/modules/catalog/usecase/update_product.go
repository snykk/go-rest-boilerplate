package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// UpdateProduct replaces the details of the product with the given ID, active or not, and sets whether it is active;
// a nil active leaves that as it is. It returns domain.ErrProductNotFound, an error of domain.NewProduct for a part it
// refuses, domain.ErrSKUTaken, domain.ErrUnknownCategory, and the store's error when it fails.
func (u *ProductUsecase) UpdateProduct(
	ctx context.Context, id string, input ProductInput, active *bool,
) (ProductView, error) {
	product, err := u.products.Update(ctx, id, func(product *domain.Product) error {
		now := u.clock.Now()
		if active != nil {
			product.SetActive(*active, now)
		}
		return product.Change(domain.ProductDetails(input), now)
	})
	if err != nil {
		return ProductView{}, err
	}
	return u.viewOf(product), nil
}
