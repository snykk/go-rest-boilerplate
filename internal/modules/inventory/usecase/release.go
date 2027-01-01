package usecase

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Release gives back what the order holds when the order was never placed. An order that was placed keeps its stock,
// and one with no reservation has none to give back. The products this makes available are announced. It returns the
// store's error when it fails.
func (u *ReservationUsecase) Release(ctx context.Context, orderID string) error {
	err := u.unit.Do(ctx, func(repositories Repositories) error {
		return u.update(ctx, repositories, orderID, always((*domain.Reservation).Release))
	})
	if errors.Is(err, domain.ErrReservationNotFound) {
		return nil
	}
	return err
}
