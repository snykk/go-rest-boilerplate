package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// SetStock records a count of onHand units of the product with the given ID, active or not, the reserved ones included,
// and announces the product when the count made it available, both or neither. It returns domain.ErrInvalidOnHand,
// domain.ErrProductNotFound for an unknown ID, and the error of the store or of the catalog when it fails.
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

	var update domain.StockUpdate
	err = u.unit.Do(ctx, func(repositories Repositories) error {
		var err error
		if update, err = repositories.Stock.SetOnHand(ctx, productID, onHand); err != nil {
			return err
		}
		return u.announce.available(ctx, repositories.Events, update)
	})
	if err != nil {
		return StockView{}, err
	}
	return stockViewOf(update.After), nil
}
