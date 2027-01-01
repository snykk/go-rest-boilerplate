package usecase

import "context"

// Unsubscribe removes the account's alert for the product, if it has one. It returns the store's error when it fails.
func (u *NotificationUsecase) Unsubscribe(ctx context.Context, accountID, productID string) error {
	return u.deps.Alerts.Delete(ctx, accountID, productID)
}
