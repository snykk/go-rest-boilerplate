package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// CreateVoucher stores a new voucher with the given terms. It returns an error of domain.NewVoucher for a term it
// refuses, domain.ErrCodeTaken, and the store's error when it fails.
func (u *VoucherUsecase) CreateVoucher(ctx context.Context, terms domain.Terms) (VoucherView, error) {
	voucher, err := domain.NewVoucher(u.ids.NewID(), terms, u.clock.Now())
	if err != nil {
		return VoucherView{}, err
	}

	if err := u.vouchers.Create(ctx, voucher); err != nil {
		return VoucherView{}, err
	}
	return viewOf(voucher), nil
}
