package postgres

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// holdQuery selects the hold of an order, with its voucher's code.
const holdQuery = `SELECT hold.order_id, hold.voucher_id, voucher.code, hold.account_id, hold.discount, hold.state,
	hold.expires_at
	FROM voucher_holds hold JOIN vouchers voucher ON voucher.id = hold.voucher_id
	WHERE hold.order_id = $1`

type holdRow struct {
	OrderID   string    `db:"order_id"`
	VoucherID string    `db:"voucher_id"`
	Code      string    `db:"code"`
	AccountID string    `db:"account_id"`
	Discount  int64     `db:"discount"`
	State     string    `db:"state"`
	ExpiresAt time.Time `db:"expires_at"`
}

func (r holdRow) toDomain() *domain.Hold {
	return domain.RestoreHold(domain.HoldStored{
		OrderID:   r.OrderID,
		VoucherID: r.VoucherID,
		Code:      r.Code,
		AccountID: r.AccountID,
		Discount:  r.Discount,
		State:     domain.HoldState(r.State),
		ExpiresAt: r.ExpiresAt.UTC(),
	})
}
