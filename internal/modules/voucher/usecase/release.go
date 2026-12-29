package usecase

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// Release gives back the voucher of an order that was never placed. An order that was placed keeps it, and one that
// holds none has none to give back. It returns the store's error when it fails.
func (u *HoldUsecase) Release(ctx context.Context, orderID string) error {
	err := u.holds.Update(ctx, orderID, func(hold *domain.Hold) error {
		hold.Release()
		return nil
	})
	if errors.Is(err, domain.ErrHoldNotFound) {
		return nil
	}
	return err
}
