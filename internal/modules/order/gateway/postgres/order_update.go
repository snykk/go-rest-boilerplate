package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Update applies change to the order with the given ID and saves its state, its payment, its tracking and its new
// history while it holds the order's row lock; the rest of an order never changes. It runs in a transaction of its own,
// or in a savepoint when the repository runs on a transaction. It returns the saved order, domain.ErrOrderNotFound, or
// change's error with nothing saved.
func (r *OrderRepo) Update(
	ctx context.Context, id string, change func(order *domain.Order) error,
) (*domain.Order, error) {
	var order *domain.Order
	err := database.InTransaction(ctx, r.db, "change order", func(transaction pgx.Tx) error {
		var err error
		order, err = queryOrder(ctx, transaction, "lock order",
			`SELECT `+orderColumns+` FROM orders WHERE id = $1 FOR UPDATE`, id)
		if err != nil {
			return err
		}
		recorded := len(order.Stored().History)
		if err := change(order); err != nil {
			return err
		}

		saved := order.Stored()
		_, err = transaction.Exec(ctx, `UPDATE orders SET state = $2, payment_id = $3, tracking = $4 WHERE id = $1`,
			id, saved.State, saved.PaymentID, saved.Tracking)
		if err != nil {
			return errstack.Wrap(err, "update order")
		}
		return insertHistory(ctx, transaction, id, saved.History, recorded)
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}
