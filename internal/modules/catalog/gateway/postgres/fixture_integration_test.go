//go:build integration

package postgres_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) // whole seconds: Postgres keeps microseconds

// newPool is a pool on a database of the test's own, migrated with the real migrations.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testenv.Postgres(t, migrations.FS)
}

// newCategory is a category under parentID, or at the top for "", that is not stored.
func newCategory(name, parentID string) *domain.Category {
	return domain.RestoreCategory(domain.CategoryStored{ID: id.New(), Name: name, ParentID: parentID})
}

// storeCategory stores a category under parentID, or at the top for "", and returns its ID.
func storeCategory(t *testing.T, pool *pgxpool.Pool, name, parentID string) string {
	t.Helper()
	category := newCategory(name, parentID)
	if err := postgres.NewCategoryRepo(pool).Create(t.Context(), category); err != nil {
		t.Fatalf("Create category %s = %v, want nil", name, err)
	}
	return category.ID()
}

// newProduct is an active product called name that is not stored, created createdAfter after baseTime.
func newProduct(sku, name, categoryID string, price int64, createdAfter time.Duration) *domain.Product {
	return domain.RestoreProduct(domain.ProductStored{
		ID: id.New(),
		Details: domain.ProductDetails{
			SKU:         sku,
			Name:        name,
			Description: "Two\nlines.",
			CategoryID:  categoryID,
			Price:       price,
		},
		Active:    true,
		CreatedAt: baseTime.Add(createdAfter),
		UpdatedAt: baseTime.Add(createdAfter),
	})
}

// storeProduct stores product and returns it.
func storeProduct(t *testing.T, pool *pgxpool.Pool, product *domain.Product) *domain.Product {
	t.Helper()
	if err := postgres.NewProductRepo(pool).Create(t.Context(), product); err != nil {
		t.Fatalf("Create product %s = %v, want nil", product.Details().SKU, err)
	}
	return product
}

// deactivate takes the product out of the catalog at baseTime.
func deactivate(product *domain.Product) error {
	product.SetActive(false, baseTime)
	return nil
}
