package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// SetOnHand records that onHand units of the product, whose ID is a UUID, are in the store, keeps the reserved ones,
// and returns the stock.
func (r *StockRepo) SetOnHand(ctx context.Context, productID string, onHand int) (domain.Stock, error) {
	stock := domain.Stock{ProductID: productID}
	err := r.db.QueryRow(ctx,
		`INSERT INTO stock (product_id, on_hand, reserved) VALUES ($1, $2, 0)
		 ON CONFLICT (product_id) DO UPDATE SET on_hand = excluded.on_hand
		 RETURNING on_hand, reserved`, productID, onHand).
		Scan(&stock.OnHand, &stock.Reserved)
	if err != nil {
		return domain.Stock{}, errstack.Wrap(err, "set stock on hand")
	}
	return stock, nil
}
