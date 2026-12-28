package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Update applies change to the cart of the account, whose ID is a UUID, and saves it while it holds the cart's row
// lock; an account with no cart gets one. It runs in a transaction of its own, or in a savepoint when the repository
// runs on a transaction. It returns the saved cart, or change's error with nothing saved.
func (r *CartRepo) Update(
	ctx context.Context, accountID string, change func(cart *domain.Cart) error,
) (*domain.Cart, error) {
	var cart *domain.Cart
	err := database.InTransaction(ctx, r.db, "change cart", func(transaction pgx.Tx) error {
		var updatedAt time.Time
		err := transaction.QueryRow(ctx,
			`INSERT INTO carts (account_id, updated_at) VALUES ($1, now())
			 ON CONFLICT (account_id) DO UPDATE SET updated_at = carts.updated_at
			 RETURNING updated_at`, accountID).Scan(&updatedAt)
		if err != nil {
			return errstack.Wrap(err, "lock cart")
		}
		lines, err := queryLines(ctx, transaction, accountID)
		if err != nil {
			return err
		}

		cart = domain.RestoreCart(domain.CartStored{AccountID: accountID, Lines: lines, UpdatedAt: updatedAt.UTC()})
		if err := change(cart); err != nil {
			return err
		}
		return saveCart(ctx, transaction, cart.Stored())
	})
	if err != nil {
		return nil, err
	}
	return cart, nil
}

// saveCart writes stored over the account's cart, whose row the transaction holds locked.
func saveCart(ctx context.Context, transaction pgx.Tx, stored domain.CartStored) error {
	productIDs, quantities := make([]string, len(stored.Lines)), make([]int, len(stored.Lines))
	addedAt := make([]time.Time, len(stored.Lines))
	for i, line := range stored.Lines {
		productIDs[i], quantities[i], addedAt[i] = line.ProductID, line.Quantity, line.AddedAt
	}

	_, err := transaction.Exec(ctx,
		`DELETE FROM cart_items WHERE account_id = $1 AND product_id <> ALL($2::uuid[])`, stored.AccountID, productIDs)
	if err != nil {
		return errstack.Wrap(err, "delete cart items")
	}
	_, err = transaction.Exec(ctx,
		`INSERT INTO cart_items (account_id, product_id, quantity, added_at)
		 SELECT $1, line.product_id, line.quantity, line.added_at
		   FROM unnest($2::uuid[], $3::int[], $4::timestamptz[]) AS line (product_id, quantity, added_at)
		 ON CONFLICT (account_id, product_id) DO UPDATE SET quantity = EXCLUDED.quantity
		  WHERE cart_items.quantity <> EXCLUDED.quantity`, stored.AccountID, productIDs, quantities, addedAt)
	if err != nil {
		return errstack.Wrap(err, "save cart items")
	}
	_, err = transaction.Exec(ctx,
		`UPDATE carts SET updated_at = $2 WHERE account_id = $1`, stored.AccountID, stored.UpdatedAt)
	if err != nil {
		return errstack.Wrap(err, "update cart")
	}
	return nil
}
