package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ByOrder returns the payments of the order that the account made, or everyone's when accountID is empty, newest first.
func (r *PaymentRepo) ByOrder(ctx context.Context, orderID, accountID string) ([]domain.Payment, error) {
	where, args := `order_id = $1`, []any{orderID}
	if accountID != "" {
		where, args = where+` AND account_id = $2`, append(args, accountID)
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+paymentColumns+` FROM payments WHERE `+where+` ORDER BY created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, errstack.Wrap(err, "select payments of order")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[paymentRow])
	if err != nil {
		return nil, errstack.Wrap(err, "select payments of order")
	}

	payments := make([]domain.Payment, len(found))
	for i, row := range found {
		payments[i] = *row.toDomain()
	}
	return payments, nil
}
