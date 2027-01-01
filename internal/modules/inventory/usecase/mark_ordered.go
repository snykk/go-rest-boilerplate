package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// MarkOrdered keeps the reservation of a placed order until the order is paid or cancelled. One already committed or
// released stays as it is. It returns domain.ErrReservationNotFound and the store's error when it fails.
func (u *ReservationUsecase) MarkOrdered(ctx context.Context, event OrderEvent) error {
	_, _, err := u.react(ctx, event, always((*domain.Reservation).MarkOrdered))
	return err
}
