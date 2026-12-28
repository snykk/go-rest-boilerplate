// Package postgres stores the cart module's carts in the PostgreSQL tables created by the cart migrations.
package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// CartRepo stores carts in the carts and cart_items tables, one per account at most. Times are read back in UTC.
type CartRepo struct {
	db database.Querier
}

var _ usecase.CartRepository = (*CartRepo)(nil)

// NewCartRepo returns a CartRepo that runs its queries on querier.
func NewCartRepo(querier database.Querier) *CartRepo {
	return &CartRepo{db: querier}
}

type lineRow struct {
	ProductID string    `db:"product_id"`
	Quantity  int       `db:"quantity"`
	AddedAt   time.Time `db:"added_at"`
}

// queryLines returns the lines of the account's cart, in the order they were added.
func queryLines(ctx context.Context, querier database.Querier, accountID string) ([]domain.Line, error) {
	rows, err := querier.Query(ctx,
		`SELECT product_id, quantity, added_at FROM cart_items WHERE account_id = $1 ORDER BY added_at, product_id`,
		accountID)
	if err != nil {
		return nil, errstack.Wrap(err, "select cart items")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[lineRow])
	if err != nil {
		return nil, errstack.Wrap(err, "select cart items")
	}

	lines := make([]domain.Line, len(found))
	for i, row := range found {
		lines[i] = domain.Line{ProductID: row.ProductID, Quantity: row.Quantity, AddedAt: row.AddedAt.UTC()}
	}
	return lines, nil
}
