// Package postgres stores the inventory module's stock and reservations in the PostgreSQL tables created by the
// inventory migrations.
package postgres

import (
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// StockRepo stores the stock of products in the stock table, one row per product ever counted.
type StockRepo struct {
	db database.Querier
}

var _ usecase.StockRepository = (*StockRepo)(nil)

// NewStockRepo returns a StockRepo that runs its queries on querier.
func NewStockRepo(querier database.Querier) *StockRepo {
	return &StockRepo{db: querier}
}
