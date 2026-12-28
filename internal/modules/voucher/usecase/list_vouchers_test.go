package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// ListVouchers asks the store for a page within the bounds, and returns the vouchers with their use.
func TestListVouchers(t *testing.T) {
	tCases := []struct {
		name       string
		limit      int
		offset     int
		wantLimit  int
		wantOffset int
	}{
		{name: "no page size means the default", wantLimit: 2},
		{name: "a page size over the maximum is lowered to it", limit: 6, offset: 4, wantLimit: 5, wantOffset: 4},
		{name: "a negative offset means the start", limit: 3, offset: -1, wantLimit: 3},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.vouchers.EXPECT().List(gomock.Any(), tc.wantLimit, tc.wantOffset).
				Return([]domain.Voucher{*storedVoucher()}, 7, nil)

			page, err := f.voucherUseCase.ListVouchers(t.Context(), tc.limit, tc.offset)

			if err != nil {
				t.Fatalf("ListVouchers = %v, want nil", err)
			}
			if page.Total != 7 || page.Limit != tc.wantLimit || page.Offset != tc.wantOffset {
				t.Errorf("ListVouchers = total %d, limit %d, offset %d, want 7, %d, %d",
					page.Total, page.Limit, page.Offset, tc.wantLimit, tc.wantOffset)
			}
			if len(page.Items) != 1 || page.Items[0].Held != 3 || page.Items[0].Redeemed != 40 {
				t.Errorf("ListVouchers = %+v, want one voucher with 3 uses held and 40 redeemed", page.Items)
			}
		})
	}
}

// A failure of the store passes through.
func TestListVouchersFailure(t *testing.T) {
	f := newFixture(t)
	f.vouchers.EXPECT().List(gomock.Any(), 2, 0).Return(nil, 0, errStoreDown)

	if _, err := f.voucherUseCase.ListVouchers(t.Context(), 0, 0); !errors.Is(err, errStoreDown) {
		t.Errorf("ListVouchers = %v, want %v", err, errStoreDown)
	}
}
