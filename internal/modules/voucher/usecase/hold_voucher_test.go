package usecase_test

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// Hold stores a hold of the order with the discount on its subtotal, or passes on why the voucher refuses it. An order
// that holds a voucher already gets the discount it holds.
func TestHold(t *testing.T) {
	storing := func(accountUses int) func(f *fixture) {
		return func(f *fixture) {
			f.holds.EXPECT().Create(gomock.Any(), "WELCOME10", orderID, accountID, gomock.Any()).
				DoAndReturn(func(_ context.Context, _, _, _ string, makeHold usecase.MakeHold) (*domain.Hold, error) {
					hold, err := makeHold(storedVoucher(), accountUses)
					if err == nil && hold.Stored() != holdIn(domain.StateHeld).Stored() {
						return nil, errors.New("made another hold")
					}
					return hold, err
				})
		}
	}
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    usecase.DiscountView
		wantErr error
	}{
		{
			name: "a use is held with its discount",
			mock: storing(0),
			want: usecase.DiscountView{Code: "WELCOME10", Amount: 1000},
		},
		{name: "an account that used it is refused", mock: storing(1), wantErr: domain.ErrAccountLimit},
		{
			name: "an order that holds one already keeps its discount",
			mock: func(f *fixture) {
				f.holds.EXPECT().Create(gomock.Any(), "WELCOME10", orderID, accountID, gomock.Any()).
					Return(holdIn(domain.StateOrdered), nil)
			},
			want: usecase.DiscountView{Code: "WELCOME10", Amount: 1000},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.holdUseCase.Hold(t.Context(), "welcome10", domain.HoldRequest{
				OrderID:   orderID,
				AccountID: accountID,
				Subtotal:  10_000,
				ExpiresAt: baseTime,
			})

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("Hold = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
