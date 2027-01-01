package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Restock puts the units of a refunded order back in the store, once however often the event comes. Before the payment
// was seen it fails, so that the event comes again.
func TestRestock(t *testing.T) {
	updated := func(reservation *domain.Reservation) func(f *fixture) {
		return func(f *fixture) {
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(reservation)
		}
	}
	tCases := []struct {
		name string
		mock func(f *fixture)
		want error
	}{
		{name: "a paid order", mock: updated(reservationIn(domain.StateCommitted))},
		{name: "an order refunded before", mock: updated(reservationIn(domain.StateRestocked))},
		{
			name: "an order whose payment was not seen yet",
			mock: updated(reservationIn(domain.StateOrdered)),
			want: domain.ErrNotCommitted,
		},
		{
			name: "an event handled before",
			mock: func(f *fixture) { f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(true, nil) },
		},
		{
			name: "an unknown order",
			mock: func(f *fixture) {
				f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
				f.reservations.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(nil, domain.ErrReservationNotFound)
			},
			want: domain.ErrReservationNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.reservationUseCase.Restock(t.Context(), placed); !errors.Is(err, tc.want) {
				t.Errorf("Restock = %v, want %v", err, tc.want)
			}
		})
	}
}
