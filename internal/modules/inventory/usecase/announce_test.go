package usecase_test

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Every use case that gives units back announces each product that became available, and no other. When the
// announcement fails, so does the use case.
func TestUnitsGivenBack(t *testing.T) {
	seen := func(f *fixture) { f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil) }
	ways := []struct {
		name string
		from domain.ReservationState
		mock func(f *fixture)
		run  func(ctx context.Context, f *fixture) error
	}{
		{
			name: "a cancelled order",
			from: domain.StateOrdered,
			mock: seen,
			run:  func(ctx context.Context, f *fixture) error { return f.reservationUseCase.Cancel(ctx, placed) },
		},
		{
			name: "a refunded order",
			from: domain.StateCommitted,
			mock: seen,
			run:  func(ctx context.Context, f *fixture) error { return f.reservationUseCase.Restock(ctx, placed) },
		},
		{
			name: "a checkout that failed",
			from: domain.StateHeld,
			mock: func(*fixture) {},
			run:  func(ctx context.Context, f *fixture) error { return f.reservationUseCase.Release(ctx, orderID) },
		},
		{
			name: "an expired reservation",
			from: domain.StateHeld,
			mock: func(f *fixture) {
				f.reservations.EXPECT().Expired(gomock.Any(), baseTime, 500).Return([]string{orderID}, nil)
			},
			run: func(ctx context.Context, f *fixture) error {
				_, err := f.reservationUseCase.ReleaseExpired(ctx)
				return err
			},
		},
	}

	for _, way := range ways {
		for _, wantErr := range []error{nil, errStoreDown} {
			name := way.name
			if wantErr != nil {
				name += " that cannot be announced"
			}
			t.Run(name, func(t *testing.T) {
				f := newFixture(t)
				way.mock(f)
				f.expectUpdate(reservationIn(way.from),
					counted("product-0", 1, 3, 0), counted(productID, 2, 4, 2), counted("product-2", 0, 2, 2))
				f.events.EXPECT().StockAvailable(gomock.Any(), contract.StockAvailable{
					EventID:   "id-1",
					ProductID: productID,
					At:        baseTime,
					Available: 2,
				}).Return(wantErr)

				if err := way.run(t.Context(), f); !errors.Is(err, wantErr) {
					t.Errorf("use case = %v, want %v", err, wantErr)
				}
			})
		}
	}
}
