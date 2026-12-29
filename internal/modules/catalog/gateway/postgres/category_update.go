package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// Update applies change to the category with the given ID and saves it, one change of the tree after the other. It
// returns domain.ErrCategoryNotFound when there is no such category, including when id is not a UUID, change's error
// with nothing saved, the errors of Create, and domain.ErrInvalidParent for a parent given to a category that has
// children.
func (r *CategoryRepo) Update(
	ctx context.Context, id string, change func(category *domain.Category) error,
) (*domain.Category, error) {
	var category *domain.Category
	err := database.InTransaction(ctx, r.db, "change category", func(transaction pgx.Tx) error {
		if err := lockTree(ctx, transaction); err != nil {
			return err
		}

		var row categoryRow
		var hasChildren bool
		err := transaction.QueryRow(ctx,
			`SELECT id, name, coalesce(parent_id::text, ''),
			        EXISTS (SELECT 1 FROM categories child WHERE child.parent_id = category.id)
			   FROM categories category WHERE id = $1`, id).
			Scan(&row.ID, &row.Name, &row.ParentID, &hasChildren)
		if err != nil {
			return translateCategory(err, "select category")
		}

		category = row.toDomain()
		if err := change(category); err != nil {
			return err
		}
		saved := category.Stored()
		if saved.ParentID != "" && hasChildren {
			return domain.ErrInvalidParent
		}
		if err := checkParent(ctx, transaction, saved.ParentID); err != nil {
			return err
		}

		_, err = transaction.Exec(ctx, `UPDATE categories SET name = $2, parent_id = $3 WHERE id = $1`,
			saved.ID, saved.Name, nullable(saved.ParentID))
		if err != nil {
			return translateCategory(err, "update category")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return category, nil
}
