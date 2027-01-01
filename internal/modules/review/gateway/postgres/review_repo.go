// Package postgres stores the review module's reviews in the PostgreSQL table created by the review migrations.
package postgres

import (
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
)

// ReviewRepo stores reviews in the reviews table, with at most one of each account for each product. IDs are UUIDs, and
// times are read back in UTC.
type ReviewRepo struct {
	db database.Querier
}

var _ usecase.ReviewRepository = (*ReviewRepo)(nil)

// NewReviewRepo returns a ReviewRepo that runs its queries on querier.
func NewReviewRepo(querier database.Querier) *ReviewRepo {
	return &ReviewRepo{db: querier}
}
