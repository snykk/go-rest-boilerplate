package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// UpdateAddress replaces every part of the user's address at the current time, saves nothing when a part is refused,
// and passes the store's errors on.
func TestUpdateAddress(t *testing.T) {
	created := baseTime.Add(-time.Hour)
	expectUpdate := func(f *addressFixture) {
		f.addresses.EXPECT().Update(gomock.Any(), userID, addressID, gomock.Any()).
			DoAndReturn(func(
				_ context.Context, _, _ string, change func(address *domain.Address) error,
			) (*domain.Address, error) {
				address := domain.RestoreAddress(domain.AddressStored{
					ID:        addressID,
					UserID:    userID,
					Details:   domain.AddressDetails{Recipient: "Ada", Street: "Old", City: "Old", PostalCode: "1"},
					CreatedAt: created,
					UpdatedAt: created,
				})
				if err := change(address); err != nil {
					return nil, err
				}
				return address, nil
			})
	}
	changed := addressView(addressID, baseTime)
	changed.CreatedAt = created
	tCases := []struct {
		name    string
		input   usecase.AddressInput
		mock    func(f *addressFixture)
		want    usecase.AddressView
		wantErr error
	}{
		{name: "valid details replace the address", input: inputFixture(), mock: expectUpdate, want: changed},
		{
			name:    "an address without a recipient is refused",
			input:   usecase.AddressInput{Street: "Jl. Sudirman 1", City: "Jakarta", PostalCode: "10110"},
			mock:    expectUpdate,
			wantErr: domain.ErrInvalidRecipient,
		},
		{
			name:  "an address the user does not hold is not found",
			input: inputFixture(),
			mock: func(f *addressFixture) {
				f.addresses.EXPECT().Update(gomock.Any(), userID, addressID, gomock.Any()).
					Return(nil, domain.ErrAddressNotFound)
			},
			wantErr: domain.ErrAddressNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAddressFixture(t)
			tc.mock(f)

			got, err := f.useCase.UpdateAddress(t.Context(), userID, addressID, tc.input)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("UpdateAddress = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("UpdateAddress = %+v, want %+v", got, tc.want)
			}
		})
	}
}
