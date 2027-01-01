package postgres

import (
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// AlertRepo stores the alerts of customers in the stock_alerts table, with at most one of each account for each
// product. IDs are UUIDs. It is safe for concurrent use when it runs on a pool.
type AlertRepo struct {
	db database.Querier
}

var _ usecase.AlertRepository = (*AlertRepo)(nil)

// NewAlertRepo returns an AlertRepo that runs its queries on querier.
func NewAlertRepo(querier database.Querier) *AlertRepo {
	return &AlertRepo{db: querier}
}
