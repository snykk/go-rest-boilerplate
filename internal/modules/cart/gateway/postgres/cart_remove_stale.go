package postgres

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// RemoveStale removes at most limit carts last changed at before or earlier, oldest first, with their items, and returns
// how many it removed. It passes over a cart whose row another transaction holds locked, which is changing it.
func (r *CartRepo) RemoveStale(ctx context.Context, before time.Time, limit int) (int, error) {
	removed, err := r.db.Exec(ctx,
		`DELETE FROM carts WHERE account_id = ANY (ARRAY(
			SELECT account_id FROM carts WHERE updated_at <= $1 ORDER BY updated_at LIMIT $2 FOR UPDATE SKIP LOCKED))`,
		before, limit)
	if err != nil {
		return 0, errstack.Wrap(err, "delete stale carts")
	}
	return int(removed.RowsAffected()), nil
}
