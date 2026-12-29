package postgres

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog/domain"
)

const productColumns = "id, sku, name, description, category_id, price, active, created_at, updated_at"

type productRow struct {
	ID          string    `db:"id"`
	SKU         string    `db:"sku"`
	Name        string    `db:"name"`
	Description string    `db:"description"`
	CategoryID  string    `db:"category_id"`
	Price       int64     `db:"price"`
	Active      bool      `db:"active"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

func (r productRow) toDomain() *domain.Product {
	return domain.RestoreProduct(domain.ProductStored{
		ID: r.ID,
		Details: domain.ProductDetails{
			SKU:         r.SKU,
			Name:        r.Name,
			Description: r.Description,
			CategoryID:  r.CategoryID,
			Price:       r.Price,
		},
		Active:    r.Active,
		CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(),
	})
}
