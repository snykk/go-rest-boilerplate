package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Exists reports whether a product, active or not, has the given ID. It reports false for an ID that is not a UUID.
func (r *ProductRepo) Exists(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1)`, id).Scan(&exists)
	if malformedID(err) {
		return false, nil
	}
	if err != nil {
		return false, errstack.Wrap(err, "look up product")
	}
	return exists, nil
}
