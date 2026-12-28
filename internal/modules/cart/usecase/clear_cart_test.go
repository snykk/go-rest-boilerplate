package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"
)

// ClearCart empties the account's cart.
func TestClearCart(t *testing.T) {
	f := newFixture(t)
	cart := twoMugsAndABowl()
	f.expectUpdate(cart)

	if err := f.useCases.ClearCart(t.Context(), accountID); err != nil {
		t.Errorf("ClearCart = %v, want nil", err)
	}
	if lines := cart.Lines(); len(lines) != 0 {
		t.Errorf("ClearCart left %+v, want nothing", lines)
	}
}

// A failure of the store passes through.
func TestClearCartFailure(t *testing.T) {
	f := newFixture(t)
	f.carts.EXPECT().Update(gomock.Any(), accountID, gomock.Any()).Return(nil, errStoreDown)

	if err := f.useCases.ClearCart(t.Context(), accountID); !errors.Is(err, errStoreDown) {
		t.Errorf("ClearCart = %v, want %v", err, errStoreDown)
	}
}
