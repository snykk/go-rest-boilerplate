package account_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/account"
)

// Address copies the account's address, and reports one it does not hold in the module's own terms.
func TestAddressesAddress(t *testing.T) {
	errDown := errors.New("account down")
	tCases := []struct {
		name    string
		held    contract.Address
		err     error
		want    domain.Address
		wantErr error
	}{
		{
			name: "every part is copied",
			held: contract.Address{
				ID:         "address-1",
				Recipient:  "Ada",
				Phone:      "+44 20 7946 0000",
				Street:     "1 Main St",
				City:       "London",
				PostalCode: "N1 9GU",
				Note:       "Ring twice",
			},
			want: domain.Address{
				Recipient:  "Ada",
				Phone:      "+44 20 7946 0000",
				Street:     "1 Main St",
				City:       "London",
				PostalCode: "N1 9GU",
				Note:       "Ring twice",
			},
		},
		{name: "an address the account lacks is not found", err: contract.ErrNotFound, wantErr: domain.ErrAddressNotFound},
		{name: "a failure passes through", err: errDown, wantErr: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().Address(gomock.Any(), "account-1", "address-1").Return(tc.held, tc.err)

			got, err := account.NewAddresses(api).Address(t.Context(), "account-1", "address-1")

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("Address = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
