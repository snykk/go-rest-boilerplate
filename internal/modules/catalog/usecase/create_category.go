package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// CreateCategory stores a new category. It returns domain.ErrInvalidCategoryName, domain.ErrCategoryNameTaken,
// domain.ErrInvalidParent, and the store's error when it fails.
func (u *CategoryUsecase) CreateCategory(ctx context.Context, input CategoryInput) (CategoryView, error) {
	category, err := domain.NewCategory(u.ids.NewID(), input.Name, input.ParentID)
	if err != nil {
		return CategoryView{}, err
	}

	if err := u.categories.Create(ctx, category); err != nil {
		return CategoryView{}, err
	}
	return categoryViewOf(category), nil
}
