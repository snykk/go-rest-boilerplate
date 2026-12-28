package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// SetStock records a count of onHand units of the product with the given ID, active or not, the reserved ones
// included. It returns domain.ErrInvalidOnHand, domain.ErrProductNotFound for an unknown ID, and the error of the
// store or of the catalog when it fails.
func (u *StockUsecase) SetStock(ctx context.Context, productID string, onHand int) (StockView, error) {
	if err := domain.CheckOnHand(onHand); err != nil {
		return StockView{}, err
	}
	exists, err := u.products.Exists(ctx, productID)
	if err != nil {
		return StockView{}, err
	}
	if !exists {
		return StockView{}, domain.ErrProductNotFound
	}

	stock, err := u.stock.SetOnHand(ctx, productID, onHand)
	if err != nil {
		return StockView{}, err
	}
	return stockViewOf(stock), nil
}
