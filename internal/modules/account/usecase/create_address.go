package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// CreateAddress stores a new address of the user. It returns an error of domain.NewAddress for a part it
// refuses, domain.ErrAddressLimit when the user already holds domain.MaxAddresses, and the store's error when it
// fails.
func (u *AddressUsecase) CreateAddress(ctx context.Context, userID string, input AddressInput) (AddressView, error) {
	address, err := domain.NewAddress(u.ids.NewID(), userID, domain.AddressDetails(input), u.clock.Now())
	if err != nil {
		return AddressView{}, err
	}

	if err := u.addresses.Create(ctx, address); err != nil {
		return AddressView{}, err
	}
	return addressViewOf(address), nil
}
