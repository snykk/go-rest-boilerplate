package usecase_test

import (
	"errors"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// ListAddresses returns the user's addresses in the store's order, and the store's error when it fails.
func TestListAddresses(t *testing.T) {
	tCases := []struct {
		name    string
		mock    func(f *addressFixture)
		want    []usecase.AddressView
		wantErr error
	}{
		{
			name: "the user's addresses are returned in order",
			mock: func(f *addressFixture) {
				f.addresses.EXPECT().List(gomock.Any(), userID).Return([]domain.Address{
					*storedAddress("address-1", baseTime),
					*storedAddress("address-2", baseTime),
				}, nil)
			},
			want: []usecase.AddressView{addressView("address-1", baseTime), addressView("address-2", baseTime)},
		},
		{
			name: "a user with no address gets none",
			mock: func(f *addressFixture) {
				f.addresses.EXPECT().List(gomock.Any(), userID).Return(nil, nil)
			},
		},
		{
			name: "a store that cannot be reached fails the call",
			mock: func(f *addressFixture) {
				f.addresses.EXPECT().List(gomock.Any(), userID).Return(nil, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAddressFixture(t)
			tc.mock(f)

			got, err := f.useCase.ListAddresses(t.Context(), userID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ListAddresses = %v, want %v", err, tc.wantErr)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("ListAddresses = %+v, want %+v", got, tc.want)
			}
		})
	}
}
