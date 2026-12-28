package usecase

import "context"

// DeleteCategory removes the category with the given ID. It returns domain.ErrCategoryNotFound,
// domain.ErrCategoryNotEmpty, and the store's error when it fails.
func (u *CategoryUsecase) DeleteCategory(ctx context.Context, id string) error {
	return u.categories.Delete(ctx, id)
}
