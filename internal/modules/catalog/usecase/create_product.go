package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// CreateProduct stores a new active product. It returns an error of domain.NewProduct for a part it refuses,
// domain.ErrSKUTaken, domain.ErrUnknownCategory, and the store's error when it fails.
func (u *ProductUsecase) CreateProduct(ctx context.Context, input ProductInput) (ProductView, error) {
	product, err := domain.NewProduct(u.ids.NewID(), domain.ProductDetails(input), u.clock.Now())
	if err != nil {
		return ProductView{}, err
	}

	if err := u.products.Create(ctx, product); err != nil {
		return ProductView{}, err
	}
	return u.viewOf(product), nil
}
