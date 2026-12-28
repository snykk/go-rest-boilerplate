package usecase_test

import (
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Cancel releases the items of an order not paid yet, and leaves a paid one alone.
func TestCancel(t *testing.T) {
	tCases := []struct {
		name string
		from domain.ReservationState
		want domain.ReservationState
	}{
		{name: "the items of a placed order are released", from: domain.StateOrdered, want: domain.StateReleased},
		{name: "so are those of one not seen placed yet", from: domain.StateHeld, want: domain.StateReleased},
		{name: "a paid order stays paid", from: domain.StateCommitted, want: domain.StateCommitted},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			reservation := reservationIn(tc.from)
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(reservation)

			if err := f.reservationUseCase.Cancel(t.Context(), placed); err != nil {
				t.Fatalf("Cancel = %v, want nil", err)
			}

			if got := reservation.State(); got != tc.want {
				t.Errorf("Cancel left the reservation %s, want %s", got, tc.want)
			}
		})
	}
}
