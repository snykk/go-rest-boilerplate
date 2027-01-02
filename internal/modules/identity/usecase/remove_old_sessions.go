package usecase

import (
	"context"
	"time"
)

const (
	// sessionRetention is how long an expired session is kept. A spent token presented again within it still revokes
	// its sign-in.
	sessionRetention = 7 * 24 * time.Hour
	// sessionBatch is the most sessions RemoveOldSessions removes in one call of the store, and maxSessionBatches the
	// most calls it makes.
	sessionBatch, maxSessionBatches = 1000, 100
)

// RemoveOldSessions removes the sessions that expired more than 7 days ago, oldest expiry first and at most 100,000 of
// them, and returns how many it removed. It removes them in batches that each stand on their own: when the store fails,
// it returns the store's error with the number removed before.
func (u *UserUsecase) RemoveOldSessions(ctx context.Context) (int, error) {
	before, total := u.clock.Now().Add(-sessionRetention), 0
	for range maxSessionBatches {
		removed, err := u.sessions.RemoveExpired(ctx, before, sessionBatch)
		total += removed
		if err != nil || removed < sessionBatch {
			return total, err
		}
	}
	return total, nil
}
