package account

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

//go:generate go tool mockgen -source=api.go -destination=api_mock_test.go -package=account_test

// UserReader is the use case API needs: looking a user up by ID.
type UserReader interface {
	// Me returns the user with the given ID, or domain.ErrNotFound.
	Me(ctx context.Context, userID string) (usecase.UserView, error)
}

// AddressReader is the use case API needs: looking up an address of a user.
type AddressReader interface {
	// Address returns the user's address with the given ID, or domain.ErrAddressNotFound.
	Address(ctx context.Context, userID, addressID string) (usecase.AddressView, error)
}

// API is what other modules may call on the account module, each through a gateway of its own. It is safe for
// concurrent use.
type API struct {
	users     UserReader
	addresses AddressReader
}

// NewAPI returns an API over users and addresses.
func NewAPI(users UserReader, addresses AddressReader) *API {
	return &API{users: users, addresses: addresses}
}

// User returns the user with the given ID. It returns contract.ErrNotFound for an unknown ID, including one
// that is not a UUID, and the store's error when it fails.
func (a *API) User(ctx context.Context, id string) (contract.User, error) {
	view, err := a.users.Me(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return contract.User{}, contract.ErrNotFound
	}
	if err != nil {
		return contract.User{}, err
	}
	return contract.User{ID: view.ID, DisplayName: view.DisplayName, Email: view.Email}, nil
}

// Address returns the address of the user accountID with the ID addressID. It returns contract.ErrNotFound when
// that user holds no address with that ID, also when another user does, and the store's error when it fails.
func (a *API) Address(ctx context.Context, accountID, addressID string) (contract.Address, error) {
	view, err := a.addresses.Address(ctx, accountID, addressID)
	if errors.Is(err, domain.ErrAddressNotFound) {
		return contract.Address{}, contract.ErrNotFound
	}
	if err != nil {
		return contract.Address{}, err
	}
	return contract.Address{
		ID:         view.ID,
		Recipient:  view.Recipient,
		Phone:      view.Phone,
		Street:     view.Street,
		City:       view.City,
		PostalCode: view.PostalCode,
		Note:       view.Note,
	}, nil
}
