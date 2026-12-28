package voucher_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/voucher"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/contract"
)

// Quote, Hold and Release hand on what they are asked and what the voucher module answers.
func TestVouchers(t *testing.T) {
	expiresAt := time.Date(2026, 12, 28, 9, 15, 0, 0, time.UTC)
	given := contract.Discount{Code: "WELCOME10", Amount: 250}
	want := usecase.Discount{Code: "WELCOME10", Amount: 250}
	api := NewMockAPI(gomock.NewController(t))
	api.EXPECT().Quote(gomock.Any(), "welcome10", "account-1", int64(2500)).Return(given, nil)
	api.EXPECT().Hold(gomock.Any(), contract.HoldRequest{
		Code:      "welcome10",
		AccountID: "account-1",
		OrderID:   "order-1",
		Subtotal:  2500,
		ExpiresAt: expiresAt,
	}).Return(given, nil)
	api.EXPECT().Release(gomock.Any(), "order-1").Return(nil)
	vouchers := voucher.NewVouchers(api)

	if got, err := vouchers.Quote(t.Context(), "welcome10", "account-1", 2500); err != nil || got != want {
		t.Errorf("Quote = %+v, %v, want %+v", got, err, want)
	}
	got, err := vouchers.Hold(t.Context(), usecase.HoldRequest{
		Code:      "welcome10",
		AccountID: "account-1",
		OrderID:   "order-1",
		Subtotal:  2500,
		ExpiresAt: expiresAt,
	})
	if err != nil || got != want {
		t.Errorf("Hold = %+v, %v, want %+v", got, err, want)
	}
	if err := vouchers.Release(t.Context(), "order-1"); err != nil {
		t.Errorf("Release = %v, want nil", err)
	}
}

// Quote and Hold report each reason a voucher is refused in the module's own terms, and any other error as it is.
func TestVouchersErrors(t *testing.T) {
	errDown := errors.New("voucher down")
	tCases := []struct {
		name string
		err  error
		want error
	}{
		{name: "an unknown code", err: contract.ErrNotFound, want: domain.ErrVoucherNotFound},
		{name: "a voucher that does not apply", err: contract.ErrNotApplicable, want: domain.ErrVoucherNotApplicable},
		{name: "a voucher with no use left", err: contract.ErrExhausted, want: domain.ErrVoucherExhausted},
		{name: "an account that used it", err: contract.ErrAccountLimit, want: domain.ErrVoucherAlreadyUsed},
		{name: "a failure", err: errDown, want: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().Quote(gomock.Any(), "", "", int64(0)).Return(contract.Discount{}, tc.err)
			api.EXPECT().Hold(gomock.Any(), contract.HoldRequest{}).Return(contract.Discount{}, tc.err)
			vouchers := voucher.NewVouchers(api)

			if _, err := vouchers.Quote(t.Context(), "", "", 0); !errors.Is(err, tc.want) {
				t.Errorf("Quote = %v, want %v", err, tc.want)
			}
			if _, err := vouchers.Hold(t.Context(), usecase.HoldRequest{}); !errors.Is(err, tc.want) {
				t.Errorf("Hold = %v, want %v", err, tc.want)
			}
		})
	}
}
