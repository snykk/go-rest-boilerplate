package postgres

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// RemoveExpired removes at most limit sessions that expired before the given time, oldest expiry first, and returns how
// many it removed. It takes no user's row lock and passes over a session whose row another transaction holds locked, so
// it waits for no other change to a user's sessions.
func (r *SessionRepo) RemoveExpired(ctx context.Context, before time.Time, limit int) (int, error) {
	removed, err := r.db.Exec(ctx,
		`DELETE FROM sessions WHERE id = ANY (ARRAY(
			SELECT id FROM sessions WHERE expires_at < $1 ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED))`,
		before, limit)
	if err != nil {
		return 0, errstack.Wrap(err, "delete expired sessions")
	}
	return int(removed.RowsAffected()), nil
}
