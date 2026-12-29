// Package rest serves the catalog use cases as a JSON API: the products and the category tree for anyone, and their
// management for staff, with RFC 9457 problems for errors.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// ProductUseCases is what the handlers need from the product use cases; *usecase.ProductUsecase satisfies it, and its
// methods name the domain errors each call returns.
type ProductUseCases interface {
	// ListProducts returns a page of active products.
	ListProducts(ctx context.Context, query usecase.ProductQuery) (usecase.ProductPage, error)
	// Product returns the active product with the given ID, or domain.ErrProductNotFound.
	Product(ctx context.Context, id string) (usecase.ProductView, error)
	// CreateProduct stores a new active product.
	CreateProduct(ctx context.Context, input usecase.ProductInput) (usecase.ProductView, error)
	// UpdateProduct replaces the details of a product and, unless active is nil, whether it is active.
	UpdateProduct(ctx context.Context, id string, input usecase.ProductInput, active *bool) (usecase.ProductView, error)
	// DeactivateProduct takes a product out of the catalog.
	DeactivateProduct(ctx context.Context, id string) error
}

// CategoryUseCases is what the handlers need from the category use cases; *usecase.CategoryUsecase satisfies it, and
// its methods name the domain errors each call returns.
type CategoryUseCases interface {
	// Categories returns the category tree.
	Categories(ctx context.Context) ([]usecase.CategoryView, error)
	// CreateCategory stores a new category.
	CreateCategory(ctx context.Context, input usecase.CategoryInput) (usecase.CategoryView, error)
	// UpdateCategory replaces the name and the parent of a category.
	UpdateCategory(ctx context.Context, id string, input usecase.CategoryInput) (usecase.CategoryView, error)
	// DeleteCategory removes a category with no products and no children.
	DeleteCategory(ctx context.Context, id string) error
}

var (
	_ ProductUseCases  = (*usecase.ProductUsecase)(nil)
	_ CategoryUseCases = (*usecase.CategoryUsecase)(nil)
)
