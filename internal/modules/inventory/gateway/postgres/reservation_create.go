package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Create inserts reservation and reserves its items, or nothing when the stock of a product is short, which it returns
// as a *contract.OutOfStockError naming every such product. It changes nothing when the order already has a
// reservation. IDs are UUIDs.
func (r *ReservationRepo) Create(ctx context.Context, reservation *domain.Reservation) error {
	stored := reservation.Stored()
	return database.InTransaction(ctx, r.db, "create reservation", func(transaction pgx.Tx) error {
		tag, err := transaction.Exec(ctx,
			`INSERT INTO reservations (order_id, state, expires_at) VALUES ($1, $2, $3)
			 ON CONFLICT (order_id) DO NOTHING`, stored.OrderID, stored.State, stored.ExpiresAt)
		if err != nil {
			return errstack.Wrap(err, "insert reservation")
		}
		if tag.RowsAffected() == 0 {
			return nil
		}

		stock, err := lockStock(ctx, transaction, stored.Items)
		if err != nil {
			return err
		}
		var short []string
		for _, item := range stored.Items {
			if stock[item.ProductID].Available() < item.Quantity {
				short = append(short, item.ProductID)
			}
		}
		if len(short) > 0 {
			return &contract.OutOfStockError{ProductIDs: short}
		}

		productIDs, quantities := columnsOf(stored.Items)
		_, err = transaction.Exec(ctx,
			`INSERT INTO reservation_items (order_id, product_id, quantity)
			 SELECT $1, item.product_id, item.quantity
			   FROM unnest($2::uuid[], $3::int[]) AS item (product_id, quantity)`,
			stored.OrderID, productIDs, quantities)
		if err != nil {
			return errstack.Wrap(err, "insert reservation items")
		}
		_, err = applyStock(ctx, transaction, stock, stored.Items, domain.StockChangeBetween("", stored.State))
		return err
	})
}
