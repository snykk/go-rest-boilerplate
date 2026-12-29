package usecase

import "github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"

// CategoryView is a category as the use cases return it. ParentID is "" at the top of the tree, where Children are
// the categories under it, ordered by name.
type CategoryView struct {
	ID       string
	Name     string
	ParentID string
	Children []CategoryView
}

// CategoryInput is what staff write in a category. An empty ParentID puts it at the top of the tree.
type CategoryInput struct {
	Name     string
	ParentID string
}

// CategoryUsecase runs the use cases on categories. It is safe for concurrent use when its ports are.
type CategoryUsecase struct {
	categories CategoryRepository
	ids        IDGenerator
}

// NewCategoryUsecase returns a CategoryUsecase working with the given ports.
func NewCategoryUsecase(categories CategoryRepository, ids IDGenerator) *CategoryUsecase {
	return &CategoryUsecase{categories: categories, ids: ids}
}

func categoryViewOf(category *domain.Category) CategoryView {
	return CategoryView{ID: category.ID(), Name: category.Name(), ParentID: category.ParentID()}
}
