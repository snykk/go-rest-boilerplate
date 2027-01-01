package account_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/gateway/account"
)

// Name is the display name of the account, and never its email address.
func TestAccountsName(t *testing.T) {
	user := contract.User{ID: "account-1", DisplayName: "Ada Lovelace", Email: "ada@example.com"}
	for _, tc := range []struct {
		name string
		user contract.User
		want string
		err  error
	}{
		{name: "an account", user: user, want: "Ada Lovelace"},
		{name: "a failure passes through", err: errors.New("account down")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().User(gomock.Any(), "account-1").Return(tc.user, tc.err)

			got, err := account.NewAccounts(api).Name(t.Context(), "account-1")

			if got != tc.want || !errors.Is(err, tc.err) {
				t.Errorf("Name = %q, %v, want %q, %v", got, err, tc.want, tc.err)
			}
		})
	}
}
