package usecase

import "context"

// VoucherPage is one page of vouchers with the number of all and the page bounds that were used.
type VoucherPage struct {
	Items  []VoucherView
	Total  int
	Limit  int
	Offset int
}

// ListVouchers returns a page of vouchers, newest first. A limit of 0 or less means the default page size, one over
// its maximum the maximum, and a negative offset 0. It returns the store's error when it fails.
func (u *VoucherUsecase) ListVouchers(ctx context.Context, limit, offset int) (VoucherPage, error) {
	if limit <= 0 {
		limit = u.pageSize.Default
	}
	limit, offset = min(limit, u.pageSize.Max), max(offset, 0)

	vouchers, total, err := u.vouchers.List(ctx, limit, offset)
	if err != nil {
		return VoucherPage{}, err
	}
	page := VoucherPage{Items: make([]VoucherView, len(vouchers)), Total: total, Limit: limit, Offset: offset}
	for i := range vouchers {
		page.Items[i] = viewOf(&vouchers[i])
	}
	return page, nil
}
