package usecase

import (
	"context"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Commit takes the units of a paid order out of the store, whether or not MarkOrdered has seen the order. It reports
// oversold, and logs it at ERROR, when the reservation had been released, so its units may have been sold to someone
// else. It returns domain.ErrReservationNotFound and the store's error when it fails.
func (u *ReservationUsecase) Commit(ctx context.Context, event OrderEvent) (oversold bool, err error) {
	before, _, err := u.react(ctx, event, always((*domain.Reservation).Commit))
	if err != nil {
		return false, err
	}

	if before != domain.StateReleased {
		return false, nil
	}
	u.log.ErrorContext(ctx, "oversold", slog.String("order_id", event.OrderID))
	return true, nil
}
