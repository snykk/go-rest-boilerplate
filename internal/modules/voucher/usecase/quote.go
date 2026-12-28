package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Quote returns what the voucher with the code, in any case, would take off subtotal now for the account, without
// holding anything. It returns domain.ErrVoucherNotFound, the errors of domain.Voucher.Quote, and the store's error
// when it fails.
func (u *HoldUsecase) Quote(ctx context.Context, code, accountID string, subtotal int64) (DiscountView, error) {
	voucher, err := u.vouchers.ByCode(ctx, domain.NormalizeCode(code))
	if err != nil {
		return DiscountView{}, err
	}
	uses, err := u.holds.AccountUses(ctx, voucher.ID(), accountID)
	if err != nil {
		return DiscountView{}, err
	}

	amount, err := voucher.Quote(uses, subtotal, u.clock.Now())
	if err != nil {
		return DiscountView{}, err
	}
	return DiscountView{Code: voucher.Terms().Code, Amount: amount}, nil
}
