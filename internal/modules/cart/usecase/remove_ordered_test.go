package usecase_test

import (
	"errors"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
)

// RemoveOrdered takes the ordered units away and keeps what was added after the order. An event seen before changes
// nothing, and a failure of the inbox or of the store passes through, so the event is delivered again.
func TestRemoveOrdered(t *testing.T) {
	placed := usecase.OrderPlaced{
		ID:        "event-1",
		AccountID: accountID,
		Items:     []contract.Item{{ProductID: mugID, Quantity: 1}, {ProductID: bowlID, Quantity: 1}},
	}
	untouched := twoMugsAndABowl().Lines()
	tCases := []struct {
		name    string
		mock    func(f *fixture, cart *domain.Cart)
		want    []domain.Line
		wantErr error
	}{
		{
			name: "the ordered units go",
			mock: func(f *fixture, cart *domain.Cart) {
				f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(false, nil)
				f.expectUpdate(cart)
			},
			want: []domain.Line{{ProductID: mugID, Quantity: 1, AddedAt: baseTime}},
		},
		{
			name: "an event seen before is not applied again",
			mock: func(f *fixture, _ *domain.Cart) {
				f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(true, nil)
			},
			want: untouched,
		},
		{
			name: "an inbox failure passes through",
			mock: func(f *fixture, _ *domain.Cart) {
				f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(false, errStoreDown)
			},
			want:    untouched,
			wantErr: errStoreDown,
		},
		{
			name: "a store failure passes through",
			mock: func(f *fixture, _ *domain.Cart) {
				f.inbox.EXPECT().Seen(gomock.Any(), "event-1").Return(false, nil)
				f.carts.EXPECT().Update(gomock.Any(), accountID, gomock.Any()).Return(nil, errStoreDown)
			},
			want:    untouched,
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			cart := twoMugsAndABowl()
			tc.mock(f, cart)

			if err := f.useCases.RemoveOrdered(t.Context(), placed); !errors.Is(err, tc.wantErr) {
				t.Errorf("RemoveOrdered = %v, want %v", err, tc.wantErr)
			}

			if got := cart.Lines(); !slices.Equal(got, tc.want) {
				t.Errorf("cart = %+v, want %+v", got, tc.want)
			}
		})
	}
}
