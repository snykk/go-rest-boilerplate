package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// UpdateCategory replaces the name and the parent of the category with the given ID, and returns it without its
// children. It returns domain.ErrCategoryNotFound and the errors of CreateCategory.
func (u *CategoryUsecase) UpdateCategory(ctx context.Context, id string, input CategoryInput) (CategoryView, error) {
	category, err := u.categories.Update(ctx, id, func(category *domain.Category) error {
		return category.Change(input.Name, input.ParentID)
	})
	if err != nil {
		return CategoryView{}, err
	}
	return categoryViewOf(category), nil
}
