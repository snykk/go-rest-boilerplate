package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Create inserts voucher. It returns domain.ErrCodeTaken when another voucher has the code.
func (r *VoucherRepo) Create(ctx context.Context, voucher *domain.Voucher) error {
	stored := voucher.Stored()
	terms := stored.Terms
	_, err := r.db.Exec(ctx,
		`INSERT INTO vouchers (`+voucherColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		stored.ID, terms.Code, terms.Kind, terms.Value, terms.MinSubtotal, terms.MaxDiscount, terms.ValidFrom,
		terms.ValidUntil, terms.Quota, terms.PerAccount, stored.Use.Held, stored.Use.Redeemed, stored.CreatedAt)
	if err != nil {
		return translateVoucher(err, "insert voucher")
	}
	return nil
}
