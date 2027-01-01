package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// Subscribe has the account emailed, once, the next time the product becomes available after it was sold out. An
// account that already waits for the product keeps its alert. It returns domain.ErrProductNotFound for a product the
// store does not sell now, and the error of the catalog or the store when it fails.
func (u *NotificationUsecase) Subscribe(ctx context.Context, accountID, productID string) error {
	sold, err := u.deps.Products.Names(ctx, []string{productID})
	if err != nil {
		return err
	}
	if _, ok := sold[productID]; !ok {
		return domain.ErrProductNotFound
	}
	return u.deps.Alerts.Create(ctx, domain.Alert{
		AccountID: accountID,
		ProductID: productID,
		CreatedAt: u.deps.Clock.Now(),
	})
}
