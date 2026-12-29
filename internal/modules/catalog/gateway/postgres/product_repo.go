// Package postgres stores the catalog module's products and categories in the PostgreSQL tables created by the
// catalog migrations.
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

// ProductRepo stores products in the products table, with at most one product per SKU. Times are read back in UTC.
type ProductRepo struct {
	db database.Querier
}

var _ usecase.ProductRepository = (*ProductRepo)(nil)

// NewProductRepo returns a ProductRepo that runs its queries on querier.
func NewProductRepo(querier database.Querier) *ProductRepo {
	return &ProductRepo{db: querier}
}

// queryProduct returns the one product that query, run on querier with args, selects. It returns
// domain.ErrProductNotFound when the query selects none or is given an ID that is not a UUID.
func queryProduct(
	ctx context.Context, querier database.Querier, operation, query string, args ...any,
) (*domain.Product, error) {
	rows, err := querier.Query(ctx, query, args...)
	if err != nil {
		return nil, translateProduct(err, operation)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[productRow])
	if err != nil {
		return nil, translateProduct(err, operation)
	}
	return row.toDomain(), nil
}

// collectProducts returns the products of rows, closing them.
func collectProducts(rows pgx.Rows) ([]domain.Product, error) {
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[productRow])
	if err != nil {
		return nil, err
	}

	products := make([]domain.Product, len(found))
	for i, row := range found {
		products[i] = *row.toDomain()
	}
	return products, nil
}

func translateProduct(err error, operation string) error {
	switch {
	case errors.Is(err, pgx.ErrNoRows), malformedID(err):
		return domain.ErrProductNotFound
	case violates(err, codeUniqueViolation, "products_sku_key"):
		return domain.ErrSKUTaken
	case violates(err, codeForeignKeyViolation, "products_category_id_fkey"):
		return domain.ErrUnknownCategory
	}
	return errstack.Wrap(err, operation)
}
