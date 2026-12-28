package usecase_test

import (
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Cancel releases the use of an order not paid yet, and leaves a redeemed one alone.
func TestCancel(t *testing.T) {
	tCases := []struct {
		name string
		from domain.HoldState
		want domain.HoldState
	}{
		{name: "the use of a placed order is released", from: domain.StateOrdered, want: domain.StateReleased},
		{name: "so is that of one not seen placed yet", from: domain.StateHeld, want: domain.StateReleased},
		{name: "a redeemed use stays redeemed", from: domain.StateRedeemed, want: domain.StateRedeemed},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			hold := holdIn(tc.from)
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(hold)

			if err := f.holdUseCase.Cancel(t.Context(), placed); err != nil {
				t.Fatalf("Cancel = %v, want nil", err)
			}

			if got := hold.State(); got != tc.want {
				t.Errorf("Cancel left the hold %s, want %s", got, tc.want)
			}
		})
	}
}
