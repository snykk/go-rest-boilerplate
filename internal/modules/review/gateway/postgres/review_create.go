package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

const codeUniqueViolation = "23505"

// Create inserts review. It returns domain.ErrReviewExists when its account has a review of the product.
func (r *ReviewRepo) Create(ctx context.Context, review *domain.Review) error {
	_, err := r.db.Exec(ctx, `INSERT INTO reviews (`+reviewColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		review.ID, review.ProductID, review.AccountID, review.Author, review.Rating, review.Body, review.CreatedAt)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok &&
		pgErr.Code == codeUniqueViolation && pgErr.ConstraintName == "reviews_product_id_account_id_key" {
		return domain.ErrReviewExists
	}
	return errstack.Wrap(err, "insert review")
}
