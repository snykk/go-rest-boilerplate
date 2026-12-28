package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/usecase"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

const (
	productID  = "product-1"
	categoryID = "category-1"
)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// sequenceIDs names new entities "id-1", "id-2" and so on.
type sequenceIDs struct{ last int }

func (s *sequenceIDs) NewID() string {
	s.last++
	return fmt.Sprintf("id-%d", s.last)
}

// fixture is the use cases of the catalog over mocked repositories, at baseTime, in a store that sells in USD and
// lists 20 products a page, or 100 at most.
type fixture struct {
	products        *MockProductRepository
	categories      *MockCategoryRepository
	productUseCase  *usecase.ProductUsecase
	categoryUseCase *usecase.CategoryUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		products:   NewMockProductRepository(controller),
		categories: NewMockCategoryRepository(controller),
	}
	f.productUseCase = usecase.NewProductUsecase(usecase.ProductDeps{
		Products: f.products,
		Clock:    fixedClock{},
		IDs:      &sequenceIDs{},
		Currency: "USD",
		PageSize: usecase.PageSize{Default: 20, Max: 100},
	})
	f.categoryUseCase = usecase.NewCategoryUsecase(f.categories, &sequenceIDs{})
	return f
}

// expectUpdate makes the store hold product and apply the change it is given to it, as a repository does.
func (f *fixture) expectUpdate(product *domain.Product) {
	f.products.EXPECT().Update(gomock.Any(), product.ID(), gomock.Any()).
		DoAndReturn(func(
			_ context.Context, _ string, change func(product *domain.Product) error,
		) (*domain.Product, error) {
			if err := change(product); err != nil {
				return nil, err
			}
			return product, nil
		})
}

// inputFixture is a mug as staff write it.
func inputFixture() usecase.ProductInput {
	return usecase.ProductInput{
		SKU:         "MUG-01",
		Name:        "Mug",
		Description: "Holds tea.",
		CategoryID:  categoryID,
		Price:       1250,
	}
}

// inputWith is inputFixture with one change made.
func inputWith(change func(input *usecase.ProductInput)) usecase.ProductInput {
	input := inputFixture()
	change(&input)
	return input
}

// storedProduct is the mug as the store keeps it under id, created an hour before baseTime.
func storedProduct(id string, active bool) *domain.Product {
	return domain.RestoreProduct(domain.ProductStored{
		ID:        id,
		Details:   domain.ProductDetails(inputFixture()),
		Active:    active,
		CreatedAt: baseTime.Add(-time.Hour),
		UpdatedAt: baseTime.Add(-time.Hour),
	})
}

// viewWith is storedProduct(productID, true) as the use cases return it, with one change made.
func viewWith(change func(view *usecase.ProductView)) usecase.ProductView {
	view := usecase.ProductView{
		ID:          productID,
		SKU:         "MUG-01",
		Name:        "Mug",
		Description: "Holds tea.",
		CategoryID:  categoryID,
		Price:       1250,
		Currency:    "USD",
		Active:      true,
		CreatedAt:   baseTime.Add(-time.Hour),
		UpdatedAt:   baseTime.Add(-time.Hour),
	}
	change(&view)
	return view
}

func viewFixture() usecase.ProductView {
	return viewWith(func(*usecase.ProductView) {})
}
