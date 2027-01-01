package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// MarkOrdered keeps held items for the placed order, and leaves an order already settled alone.
func TestMarkOrdered(t *testing.T) {
	tCases := []struct {
		name string
		from domain.ReservationState
		want domain.ReservationState
	}{
		{name: "held items belong to the order", from: domain.StateHeld, want: domain.StateOrdered},
		{name: "a paid order stays paid", from: domain.StateCommitted, want: domain.StateCommitted},
		{name: "released items stay released", from: domain.StateReleased, want: domain.StateReleased},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			reservation := reservationIn(tc.from)
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(reservation)

			if err := f.reservationUseCase.MarkOrdered(t.Context(), placed); err != nil {
				t.Fatalf("MarkOrdered = %v, want nil", err)
			}

			if got := reservation.State(); got != tc.want {
				t.Errorf("MarkOrdered left the reservation %s, want %s", got, tc.want)
			}
		})
	}
}

// An event handled before changes nothing, and a failure of the inbox or of the store passes through, so the event is
// delivered again.
func TestMarkOrderedOnce(t *testing.T) {
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		wantErr error
	}{
		{
			name: "an event seen before is not applied again",
			mock: func(f *fixture) { f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(true, nil) },
		},
		{
			name:    "an inbox failure passes through",
			mock:    func(f *fixture) { f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, errStoreDown) },
			wantErr: errStoreDown,
		},
		{
			name: "an order with no reservation is an error",
			mock: func(f *fixture) {
				f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
				f.reservations.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(nil, domain.ErrReservationNotFound)
			},
			wantErr: domain.ErrReservationNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.reservationUseCase.MarkOrdered(t.Context(), placed); !errors.Is(err, tc.wantErr) {
				t.Errorf("MarkOrdered = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
