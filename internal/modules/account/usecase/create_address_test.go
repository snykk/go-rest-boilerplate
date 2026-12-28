package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// CreateAddress stores a valid address under a new ID, refuses an invalid one before it reaches the store, and
// passes the store's errors on.
func TestCreateAddress(t *testing.T) {
	tCases := []struct {
		name    string
		input   usecase.AddressInput
		mock    func(f *addressFixture)
		want    usecase.AddressView
		wantErr error
	}{
		{
			name:  "a valid address is stored for the user",
			input: inputFixture(),
			mock: func(f *addressFixture) {
				f.addresses.EXPECT().Create(gomock.Any(), storedAddress("id-1", baseTime)).Return(nil)
			},
			want: addressView("id-1", baseTime),
		},
		{
			name:    "an address without a street is refused and not stored",
			input:   usecase.AddressInput{Recipient: "Ada", City: "Jakarta", PostalCode: "10110"},
			mock:    func(*addressFixture) {},
			wantErr: domain.ErrInvalidStreet,
		},
		{
			name:  "an address past the limit is refused",
			input: inputFixture(),
			mock: func(f *addressFixture) {
				f.addresses.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrAddressLimit)
			},
			wantErr: domain.ErrAddressLimit,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAddressFixture(t)
			tc.mock(f)

			got, err := f.useCase.CreateAddress(t.Context(), userID, tc.input)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("CreateAddress = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("CreateAddress = %+v, want %+v", got, tc.want)
			}
		})
	}
}
