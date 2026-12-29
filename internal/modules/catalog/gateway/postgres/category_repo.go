package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// CategoryRepo stores categories in the categories table. The writes that shape the tree apply one after the other,
// so two at the same time cannot build one of two levels.
type CategoryRepo struct {
	db database.Querier
}

var _ usecase.CategoryRepository = (*CategoryRepo)(nil)

// NewCategoryRepo returns a CategoryRepo that runs its queries on querier.
func NewCategoryRepo(querier database.Querier) *CategoryRepo {
	return &CategoryRepo{db: querier}
}

// lockTree makes the writes that shape the tree apply one after the other until transaction ends, so none of them
// checks a parent or children that another is changing. Reads, and products that name a category, do not wait for it.
func lockTree(ctx context.Context, transaction pgx.Tx) error {
	if _, err := transaction.Exec(ctx, `LOCK TABLE categories IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return errstack.Wrap(err, "lock categories")
	}
	return nil
}

// checkParent returns domain.ErrInvalidParent unless the category with the given ID exists and has no parent. With ""
// it does nothing.
func checkParent(ctx context.Context, transaction pgx.Tx, parentID string) error {
	if parentID == "" {
		return nil
	}

	var top bool
	err := transaction.QueryRow(ctx, `SELECT parent_id IS NULL FROM categories WHERE id = $1`, parentID).Scan(&top)
	switch {
	case errors.Is(err, pgx.ErrNoRows), malformedID(err):
		return domain.ErrInvalidParent
	case err != nil:
		return errstack.Wrap(err, "select parent category")
	case !top:
		return domain.ErrInvalidParent
	}
	return nil
}

func translateCategory(err error, operation string) error {
	switch {
	case errors.Is(err, pgx.ErrNoRows), malformedID(err):
		return domain.ErrCategoryNotFound
	case violates(err, codeUniqueViolation, "categories_name_key"):
		return domain.ErrCategoryNameTaken
	}
	return errstack.Wrap(err, operation)
}

func nullable(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}
