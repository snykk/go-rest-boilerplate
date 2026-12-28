package postgres

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

const voucherColumns = `id, code, kind, value, min_subtotal, max_discount, valid_from, valid_until, quota, per_account,
	held, redeemed, created_at`

type voucherRow struct {
	ID          string    `db:"id"`
	Code        string    `db:"code"`
	Kind        string    `db:"kind"`
	Value       int64     `db:"value"`
	MinSubtotal int64     `db:"min_subtotal"`
	MaxDiscount int64     `db:"max_discount"`
	ValidFrom   time.Time `db:"valid_from"`
	ValidUntil  time.Time `db:"valid_until"`
	Quota       int       `db:"quota"`
	PerAccount  int       `db:"per_account"`
	Held        int       `db:"held"`
	Redeemed    int       `db:"redeemed"`
	CreatedAt   time.Time `db:"created_at"`
}

func (r voucherRow) toDomain() *domain.Voucher {
	return domain.RestoreVoucher(domain.VoucherStored{
		ID: r.ID,
		Terms: domain.Terms{
			Code:        r.Code,
			Kind:        domain.Kind(r.Kind),
			Value:       r.Value,
			MinSubtotal: r.MinSubtotal,
			MaxDiscount: r.MaxDiscount,
			ValidFrom:   r.ValidFrom.UTC(),
			ValidUntil:  r.ValidUntil.UTC(),
			Quota:       r.Quota,
			PerAccount:  r.PerAccount,
		},
		Use:       domain.Use{Held: r.Held, Redeemed: r.Redeemed},
		CreatedAt: r.CreatedAt.UTC(),
	})
}
