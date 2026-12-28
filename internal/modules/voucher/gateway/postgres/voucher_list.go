package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// List returns the page of vouchers from offset, newest first and limit at most, and the number of all.
func (r *VoucherRepo) List(ctx context.Context, limit, offset int) ([]domain.Voucher, int, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+voucherColumns+` FROM vouchers ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, errstack.Wrap(err, "list vouchers")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[voucherRow])
	if err != nil {
		return nil, 0, errstack.Wrap(err, "list vouchers")
	}
	vouchers := make([]domain.Voucher, len(found))
	for i, row := range found {
		vouchers[i] = *row.toDomain()
	}

	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM vouchers`).Scan(&total); err != nil {
		return nil, 0, errstack.Wrap(err, "count vouchers")
	}
	return vouchers, total, nil
}
