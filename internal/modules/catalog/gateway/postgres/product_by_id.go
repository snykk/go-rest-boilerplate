package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// ByID returns the product with the given ID, active or not. It returns domain.ErrProductNotFound when there is none,
// including when id is not a UUID.
func (r *ProductRepo) ByID(ctx context.Context, id string) (*domain.Product, error) {
	return queryProduct(ctx, r.db, "select product", `SELECT `+productColumns+` FROM products WHERE id = $1`, id)
}
