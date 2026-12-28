package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// Address returns the user's address with the given ID, and the store's error when it cannot.
func TestAddress(t *testing.T) {
	tCases := []struct {
		name    string
		address *domain.Address
		err     error
		want    usecase.AddressView
	}{
		{
			name:    "an address the user holds is returned",
			address: storedAddress(addressID, baseTime),
			want:    addressView(addressID, baseTime),
		},
		{name: "an address the user does not hold is not found", err: domain.ErrAddressNotFound},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAddressFixture(t)
			f.addresses.EXPECT().ByID(gomock.Any(), userID, addressID).Return(tc.address, tc.err)

			got, err := f.useCase.Address(t.Context(), userID, addressID)

			if !errors.Is(err, tc.err) {
				t.Fatalf("Address = %v, want %v", err, tc.err)
			}
			if got != tc.want {
				t.Errorf("Address = %+v, want %+v", got, tc.want)
			}
		})
	}
}
