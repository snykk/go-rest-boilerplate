package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// Quote finds the voucher by its code in any case and gives its discount on the subtotal, counting the uses the account
// has already. It holds nothing.
func TestQuote(t *testing.T) {
	used := func(uses int, err error) func(f *fixture) {
		return func(f *fixture) {
			f.vouchers.EXPECT().ByCode(gomock.Any(), "WELCOME10").Return(storedVoucher(), nil)
			f.holds.EXPECT().AccountUses(gomock.Any(), voucherID, accountID).Return(uses, err)
		}
	}
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    usecase.DiscountView
		wantErr error
	}{
		{
			name: "an unused voucher gives its discount",
			mock: used(0, nil),
			want: usecase.DiscountView{Code: "WELCOME10", Amount: 1000},
		},
		{name: "an account that used it is refused", mock: used(1, nil), wantErr: domain.ErrAccountLimit},
		{name: "a failure to count the uses passes through", mock: used(0, errStoreDown), wantErr: errStoreDown},
		{
			name: "an unknown code is not found",
			mock: func(f *fixture) {
				f.vouchers.EXPECT().ByCode(gomock.Any(), "WELCOME10").Return(nil, domain.ErrVoucherNotFound)
			},
			wantErr: domain.ErrVoucherNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.holdUseCase.Quote(t.Context(), " welcome10", accountID, 10_000)

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("Quote = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
