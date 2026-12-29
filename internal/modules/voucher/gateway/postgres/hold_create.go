package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Create inserts the hold makeHold returns while it holds the voucher's row lock, so concurrent holds of one voucher
// are counted one after the other. When the order already holds a voucher it returns that hold without calling
// makeHold. It returns domain.ErrVoucherNotFound for an unknown code, in upper case, and makeHold's error with nothing
// stored. IDs are UUIDs.
func (r *HoldRepo) Create(
	ctx context.Context, code, orderID, accountID string, makeHold usecase.MakeHold,
) (*domain.Hold, error) {
	var hold *domain.Hold
	err := database.InTransaction(ctx, r.db, "hold voucher", func(transaction pgx.Tx) error {
		voucher, err := queryVoucher(ctx, transaction, "lock voucher",
			`SELECT `+voucherColumns+` FROM vouchers WHERE code = $1 FOR UPDATE`, code)
		if err != nil {
			return err
		}
		hold, err = queryHold(ctx, transaction, "select hold", holdQuery, orderID)
		if !errors.Is(err, domain.ErrHoldNotFound) {
			return err
		}

		uses, err := accountUses(ctx, transaction, voucher.ID(), accountID)
		if err != nil {
			return err
		}
		hold, err = makeHold(voucher, uses)
		if err != nil {
			return err
		}

		stored := hold.Stored()
		_, err = transaction.Exec(ctx,
			`INSERT INTO voucher_holds (order_id, voucher_id, account_id, discount, state, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			stored.OrderID, stored.VoucherID, stored.AccountID, stored.Discount, stored.State, stored.ExpiresAt)
		if err != nil {
			return errstack.Wrap(err, "insert hold")
		}
		return countUse(ctx, transaction, stored.VoucherID, domain.UseChangeBetween("", stored.State))
	})
	if err != nil {
		return nil, err
	}
	return hold, nil
}
