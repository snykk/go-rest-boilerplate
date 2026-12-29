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

// HoldRepo stores holds in the voucher_holds table, one per order at most, and keeps the uses counted on the vouchers
// in step with them.
type HoldRepo struct {
	db database.Querier
}

var _ usecase.HoldRepository = (*HoldRepo)(nil)

// NewHoldRepo returns a HoldRepo that runs its queries on querier.
func NewHoldRepo(querier database.Querier) *HoldRepo {
	return &HoldRepo{db: querier}
}

// queryHold returns the hold of the order, which query selects, or domain.ErrHoldNotFound.
func queryHold(
	ctx context.Context, querier database.Querier, operation, query, orderID string,
) (*domain.Hold, error) {
	rows, err := querier.Query(ctx, query, orderID)
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[holdRow])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrHoldNotFound
	}
	if err != nil {
		return nil, errstack.Wrap(err, operation)
	}
	return row.toDomain(), nil
}

// countUse adds change to the uses counted on the voucher.
func countUse(ctx context.Context, transaction pgx.Tx, voucherID string, change domain.Use) error {
	_, err := transaction.Exec(ctx, `UPDATE vouchers SET held = held + $2, redeemed = redeemed + $3 WHERE id = $1`,
		voucherID, change.Held, change.Redeemed)
	if err != nil {
		return errstack.Wrap(err, "count voucher use")
	}
	return nil
}
