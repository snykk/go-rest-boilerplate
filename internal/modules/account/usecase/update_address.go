package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

// UpdateAddress replaces every part of the user's address with the given ID. It returns domain.ErrAddressNotFound for
// an unknown ID and for an address of another user, an error of domain.NewAddress for a part it refuses, and the
// store's error when it fails.
func (u *AddressUsecase) UpdateAddress(
	ctx context.Context, userID, addressID string, input AddressInput,
) (AddressView, error) {
	address, err := u.addresses.Update(ctx, userID, addressID, func(address *domain.Address) error {
		return address.Change(domain.AddressDetails(input), u.clock.Now())
	})
	if err != nil {
		return AddressView{}, err
	}
	return addressViewOf(address), nil
}
