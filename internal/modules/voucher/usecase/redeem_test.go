package usecase_test

import (
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Redeem counts the use of a paid order as redeemed, whatever the module saw of the order before. When it had been
// released it reports, and logs at ERROR, that the voucher is overused.
func TestRedeem(t *testing.T) {
	tCases := []struct {
		name         string
		from         domain.HoldState
		wantOverused bool
	}{
		{name: "a placed order", from: domain.StateOrdered},
		{name: "an order not seen placed yet", from: domain.StateHeld},
		{name: "an order paid before", from: domain.StateRedeemed},
		{name: "an order whose use was released", from: domain.StateReleased, wantOverused: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			hold := holdIn(tc.from)
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(hold)

			overused, err := f.holdUseCase.Redeem(t.Context(), placed)

			if err != nil || overused != tc.wantOverused {
				t.Errorf("Redeem = %t, %v, want %t, nil", overused, err, tc.wantOverused)
			}
			if got := hold.State(); got != domain.StateRedeemed {
				t.Errorf("Redeem left the hold %s, want %s", got, domain.StateRedeemed)
			}
			logged := strings.Contains(f.logs.String(), `"level":"ERROR","msg":"voucher overused"`)
			if logged != tc.wantOverused {
				t.Errorf("logs = %s, want overused %t", f.logs, tc.wantOverused)
			}
		})
	}
}
