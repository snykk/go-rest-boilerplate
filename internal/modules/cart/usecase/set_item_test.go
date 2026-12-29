package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
)

// SetItem stores a product the store sells and returns the cart priced. It removes a product, sold or not, without
// asking whether it is, and refuses an impossible quantity and a product not sold before the store changes.
func TestSetItem(t *testing.T) {
	sold := map[string]usecase.Product{mugID: {Name: "Mug", Price: 1250, Currency: "USD"}}
	tCases := []struct {
		name         string
		quantity     int
		mock         func(f *fixture)
		wantItems    int
		wantSubtotal int64
		wantErr      error
	}{
		{
			name:     "a product sold is stored and priced",
			quantity: 3,
			mock: func(f *fixture) {
				f.expectSold(sold, mugID)
				f.expectUpdate(emptyCart())
				f.expectSold(sold, mugID)
			},
			wantItems:    1,
			wantSubtotal: 3750,
		},
		{
			name: "0 removes the product",
			mock: func(f *fixture) {
				f.expectUpdate(twoMugsAndABowl())
				f.expectSold(nil, bowlID)
			},
			wantItems: 1,
		},
		{
			name:     "a product not sold is not found",
			quantity: 1,
			mock:     func(f *fixture) { f.expectSold(nil, mugID) },
			wantErr:  domain.ErrProductNotFound,
		},
		{name: "an impossible quantity is refused first", quantity: 100, wantErr: domain.ErrInvalidQuantity},
		{
			name:     "a store failure passes through",
			quantity: 1,
			mock: func(f *fixture) {
				f.expectSold(sold, mugID)
				f.carts.EXPECT().Update(gomock.Any(), accountID, gomock.Any()).Return(nil, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.mock != nil {
				tc.mock(f)
			}

			got, err := f.useCases.SetItem(t.Context(), accountID, mugID, tc.quantity)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("SetItem = %v, want %v", err, tc.wantErr)
			}
			if len(got.Items) != tc.wantItems || got.Subtotal != tc.wantSubtotal {
				t.Errorf("SetItem = %+v, want %d items for %d", got, tc.wantItems, tc.wantSubtotal)
			}
		})
	}
}
