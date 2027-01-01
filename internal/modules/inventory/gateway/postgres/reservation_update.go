package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Update applies change to the reservation of the order and saves it, with what it does to the stock, while it holds
// the reservation's row lock. It runs in a transaction of its own, or in a savepoint when the repository runs on a
// transaction. It returns the stock of each product it changed, in the order of their IDs. When the order, whose ID is
// a UUID, has no reservation it returns domain.ErrReservationNotFound, and when change fails its error, with nothing
// saved.
func (r *ReservationRepo) Update(
	ctx context.Context, orderID string, change func(reservation *domain.Reservation) error,
) ([]domain.StockUpdate, error) {
	var updates []domain.StockUpdate
	err := database.InTransaction(ctx, r.db, "change reservation", func(transaction pgx.Tx) error {
		reservation, err := lockReservation(ctx, transaction, orderID)
		if err != nil {
			return err
		}
		before := reservation.State()
		if err := change(reservation); err != nil {
			return err
		}
		if reservation.State() == before {
			return nil
		}

		saved := reservation.Stored()
		_, err = transaction.Exec(ctx, `UPDATE reservations SET state = $2 WHERE order_id = $1`, orderID, saved.State)
		if err != nil {
			return errstack.Wrap(err, "update reservation")
		}
		stockChange := domain.StockChangeBetween(before, saved.State)
		if stockChange == (domain.StockChange{}) {
			return nil
		}
		locked, err := lockStock(ctx, transaction, saved.Items)
		if err != nil {
			return err
		}
		updates, err = applyStock(ctx, transaction, locked, saved.Items, stockChange)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updates, nil
}

func lockReservation(ctx context.Context, transaction pgx.Tx, orderID string) (*domain.Reservation, error) {
	stored := domain.ReservationStored{OrderID: orderID}
	err := transaction.QueryRow(ctx,
		`SELECT state, expires_at FROM reservations WHERE order_id = $1 FOR UPDATE`, orderID).
		Scan(&stored.State, &stored.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrReservationNotFound
	}
	if err != nil {
		return nil, errstack.Wrap(err, "lock reservation")
	}

	rows, err := transaction.Query(ctx,
		`SELECT product_id, quantity FROM reservation_items WHERE order_id = $1 ORDER BY product_id`, orderID)
	if err != nil {
		return nil, errstack.Wrap(err, "select reservation items")
	}
	stored.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Item])
	if err != nil {
		return nil, errstack.Wrap(err, "select reservation items")
	}
	return domain.RestoreReservation(stored), nil
}
