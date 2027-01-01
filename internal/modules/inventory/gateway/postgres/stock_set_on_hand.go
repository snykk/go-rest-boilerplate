package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// SetOnHand records that onHand units of the product, whose ID is a UUID, are in the store, keeps the reserved ones,
// and returns the stock before and after, while it holds the lock of the product's row. It runs in a transaction of its
// own, or in a savepoint when the repository runs on a transaction.
func (r *StockRepo) SetOnHand(ctx context.Context, productID string, onHand int) (domain.StockUpdate, error) {
	before := domain.Stock{ProductID: productID}
	err := database.InTransaction(ctx, r.db, "count stock", func(transaction pgx.Tx) error {
		err := transaction.QueryRow(ctx,
			`INSERT INTO stock (product_id, on_hand, reserved) VALUES ($1, 0, 0)
			 ON CONFLICT (product_id) DO UPDATE SET on_hand = stock.on_hand
			 RETURNING on_hand, reserved`, productID).
			Scan(&before.OnHand, &before.Reserved)
		if err != nil {
			return errstack.Wrap(err, "lock stock")
		}

		_, err = transaction.Exec(ctx, `UPDATE stock SET on_hand = $2 WHERE product_id = $1`, productID, onHand)
		if err != nil {
			return errstack.Wrap(err, "set stock on hand")
		}
		return nil
	})
	if err != nil {
		return domain.StockUpdate{}, err
	}

	after := before
	after.OnHand = onHand
	return domain.StockUpdate{Before: before, After: after}, nil
}
