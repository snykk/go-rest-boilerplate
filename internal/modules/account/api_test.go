package account_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

const userID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c44"

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// User returns the user with the given ID as contract.User, and reports an unknown ID as contract.ErrNotFound.
func TestAPIUser(t *testing.T) {
	tCases := []struct {
		name    string
		view    usecase.UserView
		meErr   error
		want    contract.User
		wantErr error
	}{
		{
			name: "a user is returned with their display name and email",
			view: usecase.UserView{
				ID:          userID,
				Email:       "ada@example.com",
				DisplayName: "Ada",
				Roles:       []string{"customer"},
				Verified:    true,
				CreatedAt:   time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
			},
			want: contract.User{ID: userID, DisplayName: "Ada", Email: "ada@example.com"},
		},
		{name: "an unknown ID is contract.ErrNotFound", meErr: domain.ErrNotFound, wantErr: contract.ErrNotFound},
		{name: "a store failure passes through", meErr: errStoreDown, wantErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			users := NewMockUserReader(controller)
			users.EXPECT().Me(gomock.Any(), userID).Return(tc.view, tc.meErr)

			got, err := account.NewAPI(users, NewMockAddressReader(controller)).User(t.Context(), userID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("User = %v, want %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("User = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// Address returns the user's address as contract.Address, and reports an address the user does not hold as
// contract.ErrNotFound.
func TestAPIAddress(t *testing.T) {
	const addressID = "0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c45"
	tCases := []struct {
		name       string
		view       usecase.AddressView
		addressErr error
		want       contract.Address
		wantErr    error
	}{
		{
			name: "an address is returned with every part",
			view: usecase.AddressView{
				ID:         addressID,
				Recipient:  "Ada Lovelace",
				Phone:      "+62 812 0000 0000",
				Street:     "Jl. Sudirman 1",
				City:       "Jakarta",
				PostalCode: "10110",
				Note:       "Ring twice",
				CreatedAt:  time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
				UpdatedAt:  time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
			},
			want: contract.Address{
				ID:         addressID,
				Recipient:  "Ada Lovelace",
				Phone:      "+62 812 0000 0000",
				Street:     "Jl. Sudirman 1",
				City:       "Jakarta",
				PostalCode: "10110",
				Note:       "Ring twice",
			},
		},
		{
			name:       "an address the user does not hold is contract.ErrNotFound",
			addressErr: domain.ErrAddressNotFound,
			wantErr:    contract.ErrNotFound,
		},
		{name: "a store failure passes through", addressErr: errStoreDown, wantErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			addresses := NewMockAddressReader(controller)
			addresses.EXPECT().Address(gomock.Any(), userID, addressID).Return(tc.view, tc.addressErr)

			got, err := account.NewAPI(NewMockUserReader(controller), addresses).Address(t.Context(), userID, addressID)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Address = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("Address = %+v, want %+v", got, tc.want)
			}
		})
	}
}
