package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Update applies change to the hold of the order and saves it, with what it does to the voucher's uses, while it holds
// the hold's row lock. It runs in a transaction of its own, or in a savepoint when the repository runs on a
// transaction. It returns domain.ErrHoldNotFound when the order, whose ID is a UUID, holds no voucher, and change's
// error with nothing saved.
func (r *HoldRepo) Update(ctx context.Context, orderID string, change func(hold *domain.Hold) error) error {
	return database.InTransaction(ctx, r.db, "change hold", func(transaction pgx.Tx) error {
		hold, err := queryHold(ctx, transaction, "lock hold", holdQuery+` FOR UPDATE OF hold`, orderID)
		if err != nil {
			return err
		}
		before := hold.State()
		if err := change(hold); err != nil {
			return err
		}
		saved := hold.Stored()
		if saved.State == before {
			return nil
		}

		_, err = transaction.Exec(ctx, `UPDATE voucher_holds SET state = $2 WHERE order_id = $1`, orderID, saved.State)
		if err != nil {
			return errstack.Wrap(err, "update hold")
		}
		useChange := domain.UseChangeBetween(before, saved.State)
		if useChange == (domain.Use{}) {
			return nil
		}
		return countUse(ctx, transaction, saved.VoucherID, useChange)
	})
}
