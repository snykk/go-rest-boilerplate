package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// Create inserts product. It returns domain.ErrSKUTaken when another product has the same SKU, and
// domain.ErrUnknownCategory when no category has its CategoryID.
func (r *ProductRepo) Create(ctx context.Context, product *domain.Product) error {
	stored := product.Stored()
	details := stored.Details
	_, err := r.db.Exec(ctx,
		`INSERT INTO products (`+productColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		stored.ID, details.SKU, details.Name, details.Description, details.CategoryID, details.Price, stored.Active,
		stored.CreatedAt, stored.UpdatedAt)
	if err != nil {
		return translateProduct(err, "insert product")
	}
	return nil
}
