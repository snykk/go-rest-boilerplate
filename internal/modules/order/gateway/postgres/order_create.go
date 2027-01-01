package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Create inserts order with its lines and its history. It runs in a transaction of its own, or in a savepoint when the
// repository runs on a transaction.
func (r *OrderRepo) Create(ctx context.Context, order *domain.Order) error {
	stored := order.Stored()
	return database.InTransaction(ctx, r.db, "create order", func(transaction pgx.Tx) error {
		_, err := transaction.Exec(ctx,
			`INSERT INTO orders (`+orderColumns+`)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
			stored.ID, stored.AccountID, stored.State, stored.Currency, stored.Subtotal, stored.VoucherCode,
			stored.Discount, stored.Total, stored.Address.Recipient, stored.Address.Phone, stored.Address.Street,
			stored.Address.City, stored.Address.PostalCode, stored.Address.Note, stored.PaymentID, stored.Tracking,
			stored.PlacedAt, stored.ExpiresAt)
		if err != nil {
			return errstack.Wrap(err, "insert order")
		}

		_, err = transaction.CopyFrom(ctx, pgx.Identifier{"order_lines"},
			[]string{"order_id", "position", "product_id", "name", "quantity", "unit_price"},
			pgx.CopyFromSlice(len(stored.Lines), func(i int) ([]any, error) {
				line := stored.Lines[i]
				return []any{stored.ID, i, line.ProductID, line.Name, line.Quantity, line.UnitPrice}, nil
			}))
		if err != nil {
			return errstack.Wrap(err, "insert order lines")
		}
		return insertHistory(ctx, transaction, stored.ID, stored.History, 0)
	})
}
