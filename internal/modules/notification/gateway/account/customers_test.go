package account_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/account"
)

// Customer copies the account's name and address, and reports an unknown account in the module's own terms.
func TestCustomersCustomer(t *testing.T) {
	errDown := errors.New("account down")
	tCases := []struct {
		name    string
		user    contract.User
		err     error
		want    domain.Customer
		wantErr error
	}{
		{
			name: "an account",
			user: contract.User{ID: "account-1", DisplayName: "Ada", Email: "ada@example.com"},
			want: domain.Customer{Name: "Ada", Email: "ada@example.com"},
		},
		{name: "an unknown account", err: contract.ErrNotFound, wantErr: domain.ErrCustomerNotFound},
		{name: "a failure passes through", err: errDown, wantErr: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().User(gomock.Any(), "account-1").Return(tc.user, tc.err)

			got, err := account.NewCustomers(api).Customer(t.Context(), "account-1")

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("Customer = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
