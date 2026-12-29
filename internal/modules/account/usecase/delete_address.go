package usecase

import "context"

// DeleteAddress removes the user's address with the given ID. It returns domain.ErrAddressNotFound for an unknown
// ID and for an address of another user, and the store's error when it fails.
func (u *AddressUsecase) DeleteAddress(ctx context.Context, userID, addressID string) error {
	return u.addresses.Delete(ctx, userID, addressID)
}
