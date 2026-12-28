package usecase

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// expiredBatch is the most holds one ReleaseExpired looks at.
const expiredBatch = 500

// ReleaseExpired gives back the vouchers of the orders that were never placed and whose expiry has passed, 500 of them
// at most, and returns how many it released. A hold that fails does not stop the others; the errors are returned
// joined.
func (u *HoldUsecase) ReleaseExpired(ctx context.Context) (int, error) {
	now := u.clock.Now()
	orderIDs, err := u.holds.Expired(ctx, now, expiredBatch)
	if err != nil {
		return 0, err
	}

	released := 0
	var failures []error
	for _, orderID := range orderIDs {
		expired := false
		err := u.holds.Update(ctx, orderID, func(hold *domain.Hold) error {
			expired = hold.Expire(now)
			return nil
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
