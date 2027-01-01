package usecase

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// expiredBatch is the most reservations one ReleaseExpired looks at.
const expiredBatch = 500

// ReleaseExpired gives back the units of the reservations whose order was never placed and whose expiry has passed, 500
// of them at most, announces the products this makes available, and returns how many it released. A reservation that
// fails does not stop the others; the errors are returned joined.
func (u *ReservationUsecase) ReleaseExpired(ctx context.Context) (int, error) {
	now := u.clock.Now()
	orderIDs, err := u.reservations.Expired(ctx, now, expiredBatch)
	if err != nil {
		return 0, err
	}

	released := 0
	var failures []error
	for _, orderID := range orderIDs {
		expired := false
		err := u.unit.Do(ctx, func(repositories Repositories) error {
			return u.update(ctx, repositories, orderID, func(reservation *domain.Reservation) error {
				expired = reservation.Expire(now)
				return nil
			})
		})
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if expired {
			released++
		}
	}
	return released, errors.Join(failures...)
}
