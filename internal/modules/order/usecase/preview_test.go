package usecase_test

import (
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// Preview prices the cart as a checkout would, and holds neither stock nor a voucher.
func TestPreview(t *testing.T) {
	tCases := []struct {
		name    string
		voucher string
		mock    func(f *fixture)
		want    usecase.PreviewView
		wantErr error
	}{
		{
			name: "without a voucher",
			mock: (*fixture).expectCart,
			want: usecase.PreviewView{Lines: cartLineViews(), Currency: "USD", Subtotal: 5000, Total: 5000},
		},
		{
			name:    "with a voucher",
			voucher: "welcome10",
			mock: func(f *fixture) {
				f.expectCart()
				f.vouchers.EXPECT().Quote(gomock.Any(), "welcome10", accountID, int64(5000)).
					Return(usecase.Discount{Code: "WELCOME10", Amount: 500}, nil)
			},
			want: usecase.PreviewView{
				Lines:       cartLineViews(),
				Currency:    "USD",
				Subtotal:    5000,
				VoucherCode: "WELCOME10",
				Discount:    500,
				Total:       4500,
			},
		},
		{
			name:    "a voucher that does not apply",
			voucher: "welcome10",
			mock: func(f *fixture) {
				f.expectCart()
				f.vouchers.EXPECT().Quote(gomock.Any(), "welcome10", accountID, int64(5000)).
					Return(usecase.Discount{}, domain.ErrVoucherNotApplicable)
			},
			wantErr: domain.ErrVoucherNotApplicable,
		},
		{
			name: "an empty cart",
			mock: func(f *fixture) {
				f.carts.EXPECT().Items(gomock.Any(), accountID).Return(nil, nil)
			},
			wantErr: domain.ErrCartEmpty,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.Preview(t.Context(), accountID, tc.voucher)

			if !errors.Is(err, tc.wantErr) || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Preview = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
