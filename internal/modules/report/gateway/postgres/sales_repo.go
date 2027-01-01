// Package postgres stores the sales report in the PostgreSQL tables created by the report migrations.
package postgres

import (
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// SalesRepo stores the sales of each day and currency as a row of the sales_daily table.
type SalesRepo struct {
	db database.Querier
}

var _ usecase.SalesRepository = (*SalesRepo)(nil)

// NewSalesRepo returns a SalesRepo that runs its queries on querier.
func NewSalesRepo(querier database.Querier) *SalesRepo {
	return &SalesRepo{db: querier}
}
