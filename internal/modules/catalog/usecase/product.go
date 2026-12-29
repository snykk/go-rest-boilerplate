package usecase

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

// ProductView is a product as the use cases return it. Price is in the minor unit of Currency.
type ProductView struct {
	ID          string
	SKU         string
	Name        string
	Description string
	CategoryID  string
	Price       int64
	Currency    string
	Active      bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProductInput is what staff write in a product.
type ProductInput struct {
	SKU         string
	Name        string
	Description string
	CategoryID  string
	Price       int64
}

// ProductDeps are the ports and the settings a ProductUsecase works with.
type ProductDeps struct {
	Products ProductRepository
	Clock    Clock
	IDs      IDGenerator
	// Currency is the ISO 4217 code of the store's one currency.
	Currency string
	PageSize PageSize
}

// PageSize bounds the number of products a list returns.
type PageSize struct {
	// Default is used when a list asks for no page size.
	Default int
	// Max is the most products a list returns.
	Max int
}

// ProductUsecase runs the use cases on products. It is safe for concurrent use when its ports are.
type ProductUsecase struct {
	products ProductRepository
	clock    Clock
	ids      IDGenerator
	currency string
	pageSize PageSize
}

// NewProductUsecase returns a ProductUsecase working with deps.
func NewProductUsecase(deps ProductDeps) *ProductUsecase {
	return &ProductUsecase{
		products: deps.Products,
		clock:    deps.Clock,
		ids:      deps.IDs,
		currency: deps.Currency,
		pageSize: deps.PageSize,
	}
}

func (u *ProductUsecase) viewOf(product *domain.Product) ProductView {
	details := product.Details()
	return ProductView{
		ID:          product.ID(),
		SKU:         details.SKU,
		Name:        details.Name,
		Description: details.Description,
		CategoryID:  details.CategoryID,
		Price:       details.Price,
		Currency:    u.currency,
		Active:      product.Active(),
		CreatedAt:   product.CreatedAt(),
		UpdatedAt:   product.UpdatedAt(),
	}
}

func (u *ProductUsecase) viewsOf(products []domain.Product) []ProductView {
	views := make([]ProductView, len(products))
	for i := range products {
		views[i] = u.viewOf(&products[i])
	}
	return views
}
