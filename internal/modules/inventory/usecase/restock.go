package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Restock puts the units of a refunded order back in the store. It returns domain.ErrNotCommitted while Commit has not
// seen the payment of the order, so that the event comes again after it, domain.ErrReservationNotFound, and the store's
// error when it fails.
func (u *ReservationUsecase) Restock(ctx context.Context, event OrderEvent) error {
	_, _, err := u.react(ctx, event, (*domain.Reservation).Restock)
	return err
}
