package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// Delete removes the category with the given ID. It returns domain.ErrCategoryNotFound when there is none, including
// when id is not a UUID, and domain.ErrCategoryNotEmpty when it still has products or children.
func (r *CategoryRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM categories WHERE id = $1`, id)
	switch {
	case violates(err, codeForeignKeyViolation, "products_category_id_fkey"),
		violates(err, codeForeignKeyViolation, "categories_parent_id_fkey"):
		return domain.ErrCategoryNotEmpty
	case err != nil:
		return translateCategory(err, "delete category")
	case tag.RowsAffected() == 0:
		return domain.ErrCategoryNotFound
	}
	return nil
}
