package usecase

import "context"

// staleBatch is the most carts one RemoveStaleCarts removes.
const staleBatch = 1000

// RemoveStaleCarts removes the carts nobody changed for Deps.TTL, staleBatch at most and the oldest first, and returns
// how many it removed. It returns the store's error when it fails.
func (u *CartUsecase) RemoveStaleCarts(ctx context.Context) (int, error) {
	return u.carts.RemoveStale(ctx, u.clock.Now().Add(-u.ttl), staleBatch)
}
