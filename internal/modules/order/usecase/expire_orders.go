package usecase

import (
	"context"
	"errors"
	"time"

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
		_, cancelled, err := u.cancel(ctx, orderID, contract.ReasonExpired,
			func(order *domain.Order, now time.Time) (bool, error) {
				return order.Expire(contract.ReasonExpired, now), nil
			})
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
