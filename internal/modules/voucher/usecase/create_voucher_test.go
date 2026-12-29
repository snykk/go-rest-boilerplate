package usecase_test

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// CreateVoucher stores an unused voucher with its code in upper case and returns it, refuses terms that break a rule
// before they reach the store, and passes on that the code is taken.
func TestCreateVoucher(t *testing.T) {
	terms := termsFixture()
	written := terms
	written.Code = "welcome10"
	quotaless := terms
	quotaless.Quota = 0
	storeReturns := func(err error) func(f *fixture) {
		return func(f *fixture) {
			f.vouchers.EXPECT().Create(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, voucher *domain.Voucher) error {
					want := domain.VoucherStored{ID: voucherID, Terms: terms, CreatedAt: baseTime}
					if got := voucher.Stored(); got != want {
						return errors.New("stored another voucher")
					}
					return err
				})
		}
	}
	tCases := []struct {
		name    string
		terms   domain.Terms
		mock    func(f *fixture)
		want    usecase.VoucherView
		wantErr error
	}{
		{
			name:  "a voucher is stored unused",
			terms: written,
			mock:  storeReturns(nil),
			want: usecase.VoucherView{
				ID:         voucherID,
				Code:       "WELCOME10",
				Kind:       domain.KindPercent,
				Value:      10,
				ValidFrom:  terms.ValidFrom,
				ValidUntil: terms.ValidUntil,
				Quota:      100,
				PerAccount: 1,
				CreatedAt:  baseTime,
			},
		},
		{name: "a refused term never reaches the store", terms: quotaless, wantErr: domain.ErrInvalidQuota},
		{
			name:    "a code in use is refused",
			terms:   terms,
			mock:    storeReturns(domain.ErrCodeTaken),
			wantErr: domain.ErrCodeTaken,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.mock != nil {
				tc.mock(f)
			}

			got, err := f.voucherUseCase.CreateVoucher(t.Context(), tc.terms)

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("CreateVoucher = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
