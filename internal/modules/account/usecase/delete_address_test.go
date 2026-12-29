package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// DeleteAddress removes the user's address, and passes the store's errors on.
func TestDeleteAddress(t *testing.T) {
	tCases := []struct {
		name string
		err  error
	}{
		{name: "an address the user holds is removed"},
		{name: "an address the user does not hold is not found", err: domain.ErrAddressNotFound},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAddressFixture(t)
			f.addresses.EXPECT().Delete(gomock.Any(), userID, addressID).Return(tc.err)

			if err := f.useCase.DeleteAddress(t.Context(), userID, addressID); !errors.Is(err, tc.err) {
				t.Errorf("DeleteAddress = %v, want %v", err, tc.err)
			}
		})
	}
}
