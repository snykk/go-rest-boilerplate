package usecase_test

import (
	"errors"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
)

// Items lists the cart in the order it was filled, without asking the catalog.
func TestItems(t *testing.T) {
	f := newFixture(t)
	f.carts.EXPECT().ByAccount(gomock.Any(), accountID).Return(twoMugsAndABowl(), nil)

	got, err := f.useCases.Items(t.Context(), accountID)

	want := []contract.Item{{ProductID: mugID, Quantity: 2}, {ProductID: bowlID, Quantity: 1}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Items = %+v, %v, want %+v", got, err, want)
	}
}

// A failure of the store passes through.
func TestItemsFailure(t *testing.T) {
	f := newFixture(t)
	f.carts.EXPECT().ByAccount(gomock.Any(), accountID).Return(nil, errStoreDown)

	if _, err := f.useCases.Items(t.Context(), accountID); !errors.Is(err, errStoreDown) {
		t.Errorf("Items = %v, want %v", err, errStoreDown)
	}
}
