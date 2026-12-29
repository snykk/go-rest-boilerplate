package postgres

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ActiveByIDs returns the active products among the given IDs, in no order. It skips an ID of no product and one
// that is not a UUID.
func (r *ProductRepo) ActiveByIDs(ctx context.Context, ids []string) ([]domain.Product, error) {
	valid := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return uuid.Validate(id) != nil })
	rows, err := r.db.Query(ctx,
		`SELECT `+productColumns+` FROM products WHERE id = ANY($1::uuid[]) AND active`, valid)
	if err != nil {
		return nil, errstack.Wrap(err, "select active products")
	}
	products, err := collectProducts(rows)
	if err != nil {
		return nil, errstack.Wrap(err, "select active products")
	}
	return products, nil
}
