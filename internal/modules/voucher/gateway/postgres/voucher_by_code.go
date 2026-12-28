package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// ByCode returns the voucher with the code, in upper case, or domain.ErrVoucherNotFound.
func (r *VoucherRepo) ByCode(ctx context.Context, code string) (*domain.Voucher, error) {
	return queryVoucher(ctx, r.db, "select voucher", `SELECT `+voucherColumns+` FROM vouchers WHERE code = $1`, code)
}

func queryVoucher(
	ctx context.Context, querier database.Querier, operation, query, code string,
) (*domain.Voucher, error) {
	rows, err := querier.Query(ctx, query, code)
	if err != nil {
		return nil, translateVoucher(err, operation)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[voucherRow])
	if err != nil {
		return nil, translateVoucher(err, operation)
	}
	return row.toDomain(), nil
}
