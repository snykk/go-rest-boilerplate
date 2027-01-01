package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Release gives back held items, leaves those of a placed order, and takes an order with no reservation as released.
func TestRelease(t *testing.T) {
	tCases := []struct {
		name     string
		stored   *domain.Reservation
		storeErr error
		want     domain.ReservationState
		wantErr  error
	}{
		{name: "held items are released", stored: reservationIn(domain.StateHeld), want: domain.StateReleased},
		{name: "a placed order keeps its items", stored: reservationIn(domain.StateOrdered), want: domain.StateOrdered},
		{name: "an order with no reservation has nothing to release", storeErr: domain.ErrReservationNotFound},
		{name: "a store failure passes through", storeErr: errStoreDown, wantErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.stored != nil {
				f.expectUpdate(tc.stored)
			} else {
				f.reservations.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(nil, tc.storeErr)
			}

			if err := f.reservationUseCase.Release(t.Context(), orderID); !errors.Is(err, tc.wantErr) {
				t.Fatalf("Release = %v, want %v", err, tc.wantErr)
			}

			if tc.stored != nil && tc.stored.State() != tc.want {
				t.Errorf("Release left the reservation %s, want %s", tc.stored.State(), tc.want)
			}
		})
	}
}
