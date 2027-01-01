package postgres

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
)

const reviewColumns = `id, product_id, account_id, author, rating, body, created_at`

type reviewRow struct {
	ID        string    `db:"id"`
	ProductID string    `db:"product_id"`
	AccountID string    `db:"account_id"`
	Author    string    `db:"author"`
	Rating    int       `db:"rating"`
	Body      string    `db:"body"`
	CreatedAt time.Time `db:"created_at"`
}

func (r reviewRow) toDomain() domain.Review {
	return domain.Review{
		ID:        r.ID,
		ProductID: r.ProductID,
		AccountID: r.AccountID,
		Author:    r.Author,
		Rating:    r.Rating,
		Body:      r.Body,
		CreatedAt: r.CreatedAt.UTC(),
	}
}
