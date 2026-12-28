package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// Update applies change to the product with the given ID and saves it while it holds the product's row lock, so
// concurrent updates of one product apply one after the other. It runs in a transaction of its own, or in a savepoint
// when the repository runs on a transaction. It returns domain.ErrProductNotFound when there is no such product,
// including when id is not a UUID, change's error with nothing saved, and the errors of Create.
func (r *ProductRepo) Update(
	ctx context.Context, id string, change func(product *domain.Product) error,
) (*domain.Product, error) {
	var product *domain.Product
	err := database.InTransaction(ctx, r.db, "change product", func(transaction pgx.Tx) error {
		var err error
		product, err = queryProduct(ctx, transaction, "lock product",
			`SELECT `+productColumns+` FROM products WHERE id = $1 FOR UPDATE`, id)
		if err != nil {
			return err
		}

		if err := change(product); err != nil {
			return err
		}

		saved := product.Stored()
		details := saved.Details
		_, err = transaction.Exec(ctx,
			`UPDATE products
			    SET sku = $2, name = $3, description = $4, category_id = $5, price = $6, active = $7, updated_at = $8
			  WHERE id = $1`,
			saved.ID, details.SKU, details.Name, details.Description, details.CategoryID, details.Price,
			saved.Active, saved.UpdatedAt)
		if err != nil {
			return translateProduct(err, "update product")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return product, nil
}
