package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// MarkOrdered keeps a held use for the placed order, and leaves one already settled alone.
func TestMarkOrdered(t *testing.T) {
	tCases := []struct {
		name string
		from domain.HoldState
		want domain.HoldState
	}{
		{name: "a held use belongs to the order", from: domain.StateHeld, want: domain.StateOrdered},
		{name: "a redeemed use stays redeemed", from: domain.StateRedeemed, want: domain.StateRedeemed},
		{name: "a released use stays released", from: domain.StateReleased, want: domain.StateReleased},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			hold := holdIn(tc.from)
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(hold)

			if err := f.holdUseCase.MarkOrdered(t.Context(), placed); err != nil {
				t.Fatalf("MarkOrdered = %v, want nil", err)
			}

			if got := hold.State(); got != tc.want {
				t.Errorf("MarkOrdered left the hold %s, want %s", got, tc.want)
			}
		})
	}
}

// An event handled before changes nothing, and neither does one of an order with no voucher. A failure of the inbox or
// of the store passes through, so the event is delivered again.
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
			name: "an order with no voucher is handled",
			mock: func(f *fixture) {
				f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
				f.holds.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(domain.ErrHoldNotFound)
			},
		},
		{
			name: "a store failure passes through",
			mock: func(f *fixture) {
				f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
				f.holds.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.holdUseCase.MarkOrdered(t.Context(), placed); !errors.Is(err, tc.wantErr) {
				t.Errorf("MarkOrdered = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
