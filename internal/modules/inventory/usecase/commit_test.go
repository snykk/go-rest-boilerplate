package usecase_test

import (
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Commit takes the items of a paid order out of the store, whatever the module saw of the order before. When they had
// been released it reports, and logs at ERROR, that the order is oversold.
func TestCommit(t *testing.T) {
	tCases := []struct {
		name         string
		from         domain.ReservationState
		wantOversold bool
	}{
		{name: "a placed order", from: domain.StateOrdered},
		{name: "an order not seen placed yet", from: domain.StateHeld},
		{name: "an order paid before", from: domain.StateCommitted},
		{name: "an order whose items were released", from: domain.StateReleased, wantOversold: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			reservation := reservationIn(tc.from)
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(reservation)

			oversold, err := f.reservationUseCase.Commit(t.Context(), placed)

			if err != nil || oversold != tc.wantOversold {
				t.Errorf("Commit = %t, %v, want %t, nil", oversold, err, tc.wantOversold)
			}
			if got := reservation.State(); got != domain.StateCommitted {
				t.Errorf("Commit left the reservation %s, want %s", got, domain.StateCommitted)
			}
			if logged := strings.Contains(f.logs.String(), `"level":"ERROR","msg":"oversold"`); logged != tc.wantOversold {
				t.Errorf("logs = %s, want oversold %t", f.logs, tc.wantOversold)
			}
		})
	}
}
