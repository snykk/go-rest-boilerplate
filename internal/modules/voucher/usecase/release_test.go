package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Release gives back a held use, leaves that of a placed order, and takes an order with no voucher as released.
func TestRelease(t *testing.T) {
	tCases := []struct {
		name     string
		stored   *domain.Hold
		storeErr error
		want     domain.HoldState
		wantErr  error
	}{
		{name: "a held use is released", stored: holdIn(domain.StateHeld), want: domain.StateReleased},
		{name: "a placed order keeps its voucher", stored: holdIn(domain.StateOrdered), want: domain.StateOrdered},
		{name: "an order with no voucher has nothing to release", storeErr: domain.ErrHoldNotFound},
		{name: "a store failure passes through", storeErr: errStoreDown, wantErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.stored != nil {
				f.expectUpdate(tc.stored)
			} else {
				f.holds.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(tc.storeErr)
			}

			if err := f.holdUseCase.Release(t.Context(), orderID); !errors.Is(err, tc.wantErr) {
				t.Fatalf("Release = %v, want %v", err, tc.wantErr)
			}

			if tc.stored != nil && tc.stored.State() != tc.want {
				t.Errorf("Release left the hold %s, want %s", tc.stored.State(), tc.want)
			}
		})
	}
}
