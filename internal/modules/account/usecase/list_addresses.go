package usecase

import "context"

// ListAddresses returns the user's addresses, oldest first, or the store's error when it fails.
func (u *AddressUsecase) ListAddresses(ctx context.Context, userID string) ([]AddressView, error) {
	addresses, err := u.addresses.List(ctx, userID)
	if err != nil {
		return nil, err
	}

	views := make([]AddressView, len(addresses))
	for i := range addresses {
		views[i] = addressViewOf(&addresses[i])
	}
	return views, nil
}
