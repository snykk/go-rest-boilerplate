package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ReservationRepo stores reservations in the reservations and reservation_items tables, one per order, and keeps the
// stock table in step with them. Every write locks the reservation first and then the stock of its products in the
// order of their IDs, so writes that share products never deadlock.
type ReservationRepo struct {
	db database.Querier
}

var _ usecase.ReservationRepository = (*ReservationRepo)(nil)

// NewReservationRepo returns a ReservationRepo that runs its queries on querier.
func NewReservationRepo(querier database.Querier) *ReservationRepo {
	return &ReservationRepo{db: querier}
}

// lockStock locks the stock of the items' products, in the order of their IDs, and returns it by product. A product
// never counted is missing.
func lockStock(ctx context.Context, transaction pgx.Tx, items []domain.Item) (map[string]domain.Stock, error) {
	productIDs, _ := columnsOf(items)
	rows, err := transaction.Query(ctx,
		`SELECT product_id, on_hand, reserved FROM stock
		  WHERE product_id = ANY($1::uuid[]) ORDER BY product_id FOR UPDATE`, productIDs)
	if err != nil {
		return nil, errstack.Wrap(err, "lock stock")
	}
	locked, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Stock])
	if err != nil {
		return nil, errstack.Wrap(err, "lock stock")
	}

	stock := make(map[string]domain.Stock, len(locked))
	for _, row := range locked {
		stock[row.ProductID] = row
	}
	return stock, nil
}

// applyStock changes the stock of the items' products by change for each unit. The rows are locked by lockStock.
func applyStock(ctx context.Context, transaction pgx.Tx, items []domain.Item, change domain.StockChange) error {
	productIDs, quantities := columnsOf(items)
	_, err := transaction.Exec(ctx,
		`UPDATE stock
		    SET on_hand = stock.on_hand + $3 * item.quantity, reserved = stock.reserved + $4 * item.quantity
		   FROM unnest($1::uuid[], $2::int[]) AS item (product_id, quantity)
		  WHERE stock.product_id = item.product_id`, productIDs, quantities, change.OnHand, change.Reserved)
	if err != nil {
		return errstack.Wrap(err, "update stock")
	}
	return nil
}

// columnsOf returns the product IDs and the quantities of items, for a statement that unnests them.
func columnsOf(items []domain.Item) (productIDs []string, quantities []int) {
	for _, item := range items {
		productIDs = append(productIDs, item.ProductID)
		quantities = append(quantities, item.Quantity)
	}
	return productIDs, quantities
}
