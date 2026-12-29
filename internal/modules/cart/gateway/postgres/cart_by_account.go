package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ByAccount returns the cart of the account, whose ID is a UUID, or an empty one when it has none.
func (r *CartRepo) ByAccount(ctx context.Context, accountID string) (*domain.Cart, error) {
	var updatedAt time.Time
	err := r.db.QueryRow(ctx, `SELECT updated_at FROM carts WHERE account_id = $1`, accountID).Scan(&updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.RestoreCart(domain.CartStored{AccountID: accountID}), nil
	}
	if err != nil {
		return nil, errstack.Wrap(err, "select cart")
	}

	lines, err := queryLines(ctx, r.db, accountID)
	if err != nil {
		return nil, err
	}
	return domain.RestoreCart(domain.CartStored{
		AccountID: accountID,
		Lines:     lines,
		UpdatedAt: updatedAt.UTC(),
	}), nil
}
