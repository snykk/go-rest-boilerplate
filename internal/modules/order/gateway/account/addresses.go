// Package account tells the order module where a customer has orders sent, by asking the account module's API: an
// anti-corruption layer that keeps that module's model out of this one.
package account

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

//go:generate go tool mockgen -source=addresses.go -destination=addresses_mock_test.go -package=account_test

// API is the part of the account module's API that Addresses asks.
type API interface {
	// Address returns the address of the user accountID with the ID addressID, or contract.ErrNotFound.
	Address(ctx context.Context, accountID, addressID string) (contract.Address, error)
}

// Addresses implements usecase.Addresses over the account module's API. It is safe for concurrent use when its API is.
type Addresses struct {
	api API
}

var _ usecase.Addresses = (*Addresses)(nil)

// NewAddresses returns Addresses that ask api.
func NewAddresses(api API) *Addresses {
	return &Addresses{api: api}
}

// Address returns the account's address with the given ID, domain.ErrAddressNotFound when it has none, or the API's
// error.
func (a *Addresses) Address(ctx context.Context, accountID, addressID string) (domain.Address, error) {
	address, err := a.api.Address(ctx, accountID, addressID)
	if errors.Is(err, contract.ErrNotFound) {
		return domain.Address{}, domain.ErrAddressNotFound
	}
	if err != nil {
		return domain.Address{}, err
	}
	return domain.Address{
		Recipient:  address.Recipient,
		Phone:      address.Phone,
		Street:     address.Street,
		City:       address.City,
		PostalCode: address.PostalCode,
		Note:       address.Note,
	}, nil
}
