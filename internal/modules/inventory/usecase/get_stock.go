package usecase

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Stock returns the stock of the product with the given ID, active or not; one never counted has none. It returns
// domain.ErrProductNotFound for an unknown ID, and the error of the store or of the catalog when it fails.
func (u *StockUsecase) Stock(ctx context.Context, productID string) (StockView, error) {
	stock, err := u.stock.ByProduct(ctx, productID)
	if errors.Is(err, domain.ErrProductNotFound) {
		return u.uncounted(ctx, productID)
	}
	if err != nil {
		return StockView{}, err
	}
	return stockViewOf(stock), nil
}

func (u *StockUsecase) uncounted(ctx context.Context, productID string) (StockView, error) {
	exists, err := u.products.Exists(ctx, productID)
	if err != nil {
		return StockView{}, err
	}
	if !exists {
		return StockView{}, domain.ErrProductNotFound
	}
	return StockView{ProductID: productID}, nil
}
