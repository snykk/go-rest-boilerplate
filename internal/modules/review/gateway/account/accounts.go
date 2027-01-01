// Package account tells the review module what its authors are called, by asking the account module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package account

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
)

//go:generate go tool mockgen -source=accounts.go -destination=accounts_mock_test.go -package=account_test

// API is the part of the account module's API that Accounts asks.
type API interface {
	// User returns the user with the given ID, or contract.ErrNotFound.
	User(ctx context.Context, id string) (contract.User, error)
}

// Accounts implements usecase.Accounts over the account module's API. It is safe for concurrent use when its API is.
type Accounts struct {
	api API
}

var _ usecase.Accounts = (*Accounts)(nil)

// NewAccounts returns Accounts that ask api.
func NewAccounts(api API) *Accounts {
	return &Accounts{api: api}
}

// Name returns the display name of the account, or the API's error, which is contract.ErrNotFound when there is none.
func (a *Accounts) Name(ctx context.Context, accountID string) (string, error) {
	user, err := a.api.User(ctx, accountID)
	if err != nil {
		return "", err
	}
	return user.DisplayName, nil
}
