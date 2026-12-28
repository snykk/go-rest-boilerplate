package voucher_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// Quote, Hold and Release hand their arguments on in the module's own terms and return what the use cases do.
func TestAPI(t *testing.T) {
	expiresAt := time.Date(2026, 12, 28, 9, 15, 0, 0, time.UTC)
	holder := NewMockHolder(gomock.NewController(t))
	api := voucher.NewAPI(holder)
	want := contract.Discount{Code: "WELCOME10", Amount: 1000}
	view := usecase.DiscountView{Code: "WELCOME10", Amount: 1000}
	holder.EXPECT().Quote(gomock.Any(), "welcome10", "account-1", int64(10_000)).Return(view, nil)
	holder.EXPECT().Hold(gomock.Any(), "welcome10", domain.HoldRequest{
		OrderID:   "order-1",
		AccountID: "account-1",
		Subtotal:  10_000,
		ExpiresAt: expiresAt,
	}).Return(view, nil)
	holder.EXPECT().Release(gomock.Any(), "order-1").Return(nil)

	if got, err := api.Quote(t.Context(), "welcome10", "account-1", 10_000); err != nil || got != want {
		t.Errorf("Quote = %+v, %v, want %+v", got, err, want)
	}
	got, err := api.Hold(t.Context(), contract.HoldRequest{
		Code:      "welcome10",
		AccountID: "account-1",
		OrderID:   "order-1",
		Subtotal:  10_000,
		ExpiresAt: expiresAt,
	})
	if err != nil || got != want {
		t.Errorf("Hold = %+v, %v, want %+v", got, err, want)
	}
	if err := api.Release(t.Context(), "order-1"); err != nil {
		t.Errorf("Release = %v, want nil", err)
	}
}

// Quote and Hold return the contract's error for each reason a voucher is refused, and any other error as it is.
func TestAPIErrors(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	tCases := []struct {
		name string
		err  error
		want error
	}{
		{name: "an unknown code", err: domain.ErrVoucherNotFound, want: contract.ErrNotFound},
		{name: "a voucher that does not apply", err: domain.ErrNotApplicable, want: contract.ErrNotApplicable},
		{name: "a voucher with no use left", err: domain.ErrExhausted, want: contract.ErrExhausted},
		{name: "an account that used it", err: domain.ErrAccountLimit, want: contract.ErrAccountLimit},
		{name: "a store failure", err: errStoreDown, want: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			holder := NewMockHolder(gomock.NewController(t))
			holder.EXPECT().Quote(gomock.Any(), "", "", int64(0)).Return(usecase.DiscountView{}, tc.err)
			holder.EXPECT().Hold(gomock.Any(), "", domain.HoldRequest{}).Return(usecase.DiscountView{}, tc.err)
			api := voucher.NewAPI(holder)

			if _, err := api.Quote(t.Context(), "", "", 0); !errors.Is(err, tc.want) {
				t.Errorf("Quote = %v, want %v", err, tc.want)
			}
			if _, err := api.Hold(t.Context(), contract.HoldRequest{}); !errors.Is(err, tc.want) {
				t.Errorf("Hold = %v, want %v", err, tc.want)
			}
		})
	}
}
