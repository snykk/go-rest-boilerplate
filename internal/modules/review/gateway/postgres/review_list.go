package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// List returns the page of the product's reviews from offset, newest first and limit at most, and the number of all.
func (r *ReviewRepo) List(ctx context.Context, productID string, limit, offset int) ([]domain.Review, int, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+reviewColumns+` FROM reviews WHERE product_id = $1
		  ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, productID, limit, offset)
	if err != nil {
		return nil, 0, errstack.Wrap(err, "list reviews")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[reviewRow])
	if err != nil {
		return nil, 0, errstack.Wrap(err, "list reviews")
	}
	reviews := make([]domain.Review, len(found))
	for i, row := range found {
		reviews[i] = row.toDomain()
	}

	var total int
	err = r.db.QueryRow(ctx, `SELECT count(*) FROM reviews WHERE product_id = $1`, productID).Scan(&total)
	if err != nil {
		return nil, 0, errstack.Wrap(err, "count reviews")
	}
	return reviews, total, nil
}
