package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// Create inserts category. It returns domain.ErrCategoryNameTaken when a category with the same parent has the same
// name in any case, and domain.ErrInvalidParent when its parent does not exist or has a parent.
func (r *CategoryRepo) Create(ctx context.Context, category *domain.Category) error {
	stored := category.Stored()
	return database.InTransaction(ctx, r.db, "create category", func(transaction pgx.Tx) error {
		if err := lockTree(ctx, transaction); err != nil {
			return err
		}
		if err := checkParent(ctx, transaction, stored.ParentID); err != nil {
			return err
		}

		_, err := transaction.Exec(ctx, `INSERT INTO categories (id, name, parent_id) VALUES ($1, $2, $3)`,
			stored.ID, stored.Name, nullable(stored.ParentID))
		if err != nil {
			return translateCategory(err, "insert category")
		}
		return nil
	})
}
