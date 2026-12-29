package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Hold gives the order the voucher's discount until the order expires, or says why it cannot.
func TestVoucherHold(t *testing.T) {
	voucher := domain.RestoreVoucher(domain.VoucherStored{
		ID:    "voucher-1",
		Terms: termsWith(func(*domain.Terms) {}),
	})
	request := domain.HoldRequest{
		OrderID:   "order-1",
		AccountID: "account-1",
		Subtotal:  10000,
		ExpiresAt: baseTime.Add(15 * time.Minute),
	}

	got, err := voucher.Hold(request, 0, baseTime)
	want := domain.HoldStored{
		OrderID:   "order-1",
		VoucherID: "voucher-1",
		Code:      "WELCOME10",
		AccountID: "account-1",
		Discount:  1000,
		State:     domain.StateHeld,
		ExpiresAt: baseTime.Add(15 * time.Minute),
	}
	if err != nil || got.Stored() != want {
		t.Errorf("Hold = %+v, %v, want %+v", got, err, want)
	}
	if _, err := voucher.Hold(request, 1, baseTime); !errors.Is(err, domain.ErrAccountLimit) {
		t.Errorf("Hold past the account's limit = %v, want %v", err, domain.ErrAccountLimit)
	}
}

// Each method moves a hold from the states it applies to and leaves it alone in the others, and each move changes the
// uses of the voucher accordingly.
func TestHoldTransitions(t *testing.T) {
	const held, ordered, redeemed, released = domain.StateHeld, domain.StateOrdered, domain.StateRedeemed,
		domain.StateReleased
	markOrdered, redeem, cancel, release := (*domain.Hold).MarkOrdered, (*domain.Hold).Redeem, (*domain.Hold).Cancel,
		(*domain.Hold).Release
	expireAt := func(now time.Time) func(h *domain.Hold) {
		return func(h *domain.Hold) { h.Expire(now) }
	}
	freed := domain.Use{Held: -1}
	tCases := []struct {
		name       string
		transition func(h *domain.Hold)
		from       domain.HoldState
		want       domain.HoldState
		wantUse    domain.Use
	}{
		{name: "placing the order keeps the use", transition: markOrdered, from: held, want: ordered},
		{name: "placing after the payment changes nothing", transition: markOrdered, from: redeemed, want: redeemed},
		{name: "placing after the release changes nothing", transition: markOrdered, from: released, want: released},
		{
			name:       "paying redeems the use",
			transition: redeem,
			from:       ordered,
			want:       redeemed,
			wantUse:    domain.Use{Held: -1, Redeemed: 1},
		},
		{
			name:       "paying before the placing is seen does too",
			transition: redeem,
			from:       held,
			want:       redeemed,
			wantUse:    domain.Use{Held: -1, Redeemed: 1},
		},
		{
			name:       "paying after the release takes one more use",
			transition: redeem,
			from:       released,
			want:       redeemed,
			wantUse:    domain.Use{Redeemed: 1},
		},
		{name: "a second payment changes nothing", transition: redeem, from: redeemed, want: redeemed},
		{name: "cancelling frees an ordered use", transition: cancel, from: ordered, want: released, wantUse: freed},
		{name: "cancelling frees a held use", transition: cancel, from: held, want: released, wantUse: freed},
		{name: "cancelling after the payment changes nothing", transition: cancel, from: redeemed, want: redeemed},
		{name: "releasing frees a held use", transition: release, from: held, want: released, wantUse: freed},
		{name: "releasing leaves an ordered use", transition: release, from: ordered, want: ordered},
		{name: "expiry frees a held use", transition: expireAt(baseTime), from: held, want: released, wantUse: freed},
		{name: "expiry leaves a use in its time", transition: expireAt(baseTime.Add(-1)), from: held, want: held},
		{name: "expiry leaves an ordered use", transition: expireAt(baseTime.Add(1)), from: ordered, want: ordered},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			hold := domain.RestoreHold(domain.HoldStored{State: tc.from, ExpiresAt: baseTime})

			tc.transition(hold)

			if got := hold.State(); got != tc.want {
				t.Errorf("State = %s, want %s", got, tc.want)
			}
			if got := domain.UseChangeBetween(tc.from, hold.State()); got != tc.wantUse {
				t.Errorf("UseChangeBetween = %+v, want %+v", got, tc.wantUse)
			}
		})
	}
}
