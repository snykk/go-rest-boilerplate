package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"
)

// HasDelivered asks the store for the account's delivered orders with the product.
func TestHasDelivered(t *testing.T) {
	f := newFixture(t)
	gomock.InOrder(
		f.orders.EXPECT().HasDelivered(gomock.Any(), accountID, "mug").Return(true, nil),
		f.orders.EXPECT().HasDelivered(gomock.Any(), accountID, "mug").Return(false, errStoreDown),
	)

	if got, err := f.useCase.HasDelivered(t.Context(), accountID, "mug"); !got || err != nil {
		t.Errorf("HasDelivered = %t, %v, want true, nil", got, err)
	}
	if got, err := f.useCase.HasDelivered(t.Context(), accountID, "mug"); got || !errors.Is(err, errStoreDown) {
		t.Errorf("HasDelivered = %t, %v, want false, %v", got, err, errStoreDown)
	}
}
