package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ByProduct returns the stock of the product with the given ID, a UUID, or domain.ErrProductNotFound when it was never
// counted.
func (r *StockRepo) ByProduct(ctx context.Context, productID string) (domain.Stock, error) {
	stock := domain.Stock{ProductID: productID}
	err := r.db.QueryRow(ctx, `SELECT on_hand, reserved FROM stock WHERE product_id = $1`, productID).
		Scan(&stock.OnHand, &stock.Reserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Stock{}, domain.ErrProductNotFound
	}
	if err != nil {
		return domain.Stock{}, errstack.Wrap(err, "select stock")
	}
	return stock, nil
}
