package usecase

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// expiredBatch is the most orders one ExpireOrders looks at.
const expiredBatch = 500

// ExpireOrders cancels the pending orders whose payment window has passed, 500 of them at most, announces each, and
// returns how many it cancelled. An order that fails does not stop the others; the errors are returned joined.
func (u *OrderUsecase) ExpireOrders(ctx context.Context) (int, error) {
	orderIDs, err := u.deps.Orders.Expired(ctx, u.deps.Clock.Now(), expiredBatch)
	if err != nil {
		return 0, err
	}

	expired := 0
	var failures []error
	for _, orderID := range orderIDs {
		cancelled, err := u.expire(ctx, orderID)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if cancelled {
			expired++
		}
	}
	return expired, errors.Join(failures...)
}

// expire cancels the order if its time has run out and announces it, both or neither, and reports whether it did.
func (u *OrderUsecase) expire(ctx context.Context, orderID string) (cancelled bool, err error) {
	now := u.deps.Clock.Now()
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		order, err := repositories.Orders.Update(ctx, orderID, func(order *domain.Order) error {
			cancelled = order.Expire(contract.ReasonExpired, now)
			return nil
		})
		if err != nil || !cancelled {
			return err
		}
		return repositories.Events.Cancelled(ctx, u.cancelled(order.Stored(), contract.ReasonExpired, now))
	})
	if err != nil {
		return false, err
	}
	return cancelled, nil
}
