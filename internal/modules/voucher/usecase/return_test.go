package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Return gives the voucher of a refunded order back, once however often the event comes, and leaves an order without
// one alone. Before the payment was seen it fails, so that the event comes again.
func TestReturn(t *testing.T) {
	updated := func(hold *domain.Hold) func(f *fixture) {
		return func(f *fixture) {
			f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
			f.expectUpdate(hold)
		}
	}
	tCases := []struct {
		name string
		mock func(f *fixture)
		want error
	}{
		{name: "a paid order", mock: updated(holdIn(domain.StateRedeemed))},
		{name: "an order refunded before", mock: updated(holdIn(domain.StateReturned))},
		{
			name: "an order whose payment was not seen yet",
			mock: updated(holdIn(domain.StateOrdered)),
			want: domain.ErrNotRedeemed,
		},
		{
			name: "an event handled before",
			mock: func(f *fixture) { f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(true, nil) },
		},
		{
			name: "an order with no voucher",
			mock: func(f *fixture) {
				f.inbox.EXPECT().Seen(gomock.Any(), placed.ID).Return(false, nil)
				f.holds.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(domain.ErrHoldNotFound)
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.holdUseCase.Return(t.Context(), placed); !errors.Is(err, tc.want) {
				t.Errorf("Return = %v, want %v", err, tc.want)
			}
		})
	}
}
