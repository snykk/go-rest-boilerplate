package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Reserve holds items for the order until expiresAt, all or none of them; the reservation outlives expiresAt once
// MarkOrdered has seen the order. Calling it again for the same order changes nothing. It returns a
// *contract.OutOfStockError naming the products that lack stock, domain.ErrInvalidReservation, and the store's error
// when it fails.
func (u *ReservationUsecase) Reserve(
	ctx context.Context, orderID string, items []domain.Item, expiresAt time.Time,
) error {
	reservation, err := domain.NewReservation(orderID, items, expiresAt)
	if err != nil {
		return err
	}
	return u.reservations.Create(ctx, reservation)
}
