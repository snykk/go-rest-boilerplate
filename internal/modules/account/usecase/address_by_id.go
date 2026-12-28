package usecase

import "context"

// Address returns the user's address with the given ID. It returns domain.ErrAddressNotFound for an unknown ID and
// for an address of another user, and the store's error when it fails.
func (u *AddressUsecase) Address(ctx context.Context, userID, addressID string) (AddressView, error) {
	address, err := u.addresses.ByID(ctx, userID, addressID)
	if err != nil {
		return AddressView{}, err
	}
	return addressViewOf(address), nil
}
