package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// AccountUses returns how many uses of the voucher the account's orders hold or have redeemed. IDs are UUIDs.
func (r *HoldRepo) AccountUses(ctx context.Context, voucherID, accountID string) (int, error) {
	return accountUses(ctx, r.db, voucherID, accountID)
}

func accountUses(ctx context.Context, querier database.Querier, voucherID, accountID string) (int, error) {
	var uses int
	err := querier.QueryRow(ctx,
		`SELECT count(*) FROM voucher_holds WHERE voucher_id = $1 AND account_id = $2 AND state NOT IN ($3, $4)`,
		voucherID, accountID, domain.StateReleased, domain.StateReturned).Scan(&uses)
	if err != nil {
		return 0, errstack.Wrap(err, "count account's voucher uses")
	}
	return uses, nil
}
