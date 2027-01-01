package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Cancel gives back the units of a cancelled order, whether or not MarkOrdered has seen the order. One already
// committed or released stays as it is. It returns domain.ErrReservationNotFound and the store's error when it fails.
func (u *ReservationUsecase) Cancel(ctx context.Context, event OrderEvent) error {
	_, _, err := u.react(ctx, event, always((*domain.Reservation).Cancel))
	return err
}
