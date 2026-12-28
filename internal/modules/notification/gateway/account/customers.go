// Package account tells the notification module whom an account belongs to, by asking the account module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package account

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

//go:generate go tool mockgen -source=customers.go -destination=customers_mock_test.go -package=account_test

// API is the part of the account module's API that Customers asks.
type API interface {
	// User returns the user with the given ID, or contract.ErrNotFound.
	User(ctx context.Context, id string) (contract.User, error)
}

// Customers implements usecase.Customers over the account module's API. It is safe for concurrent use when its API is.
type Customers struct {
	api API
}

var _ usecase.Customers = (*Customers)(nil)

// NewCustomers returns Customers that ask api.
func NewCustomers(api API) *Customers {
	return &Customers{api: api}
}

// Customer returns the name and the email address of the account, domain.ErrCustomerNotFound when there is none, or the
// API's error.
func (c *Customers) Customer(ctx context.Context, accountID string) (domain.Customer, error) {
	user, err := c.api.User(ctx, accountID)
	if errors.Is(err, contract.ErrNotFound) {
		return domain.Customer{}, domain.ErrCustomerNotFound
	}
	if err != nil {
		return domain.Customer{}, err
	}
	return domain.Customer{Name: user.DisplayName, Email: user.Email}, nil
}
