package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ByOrder returns the refunds of the order's payments, in no order.
func (r *RefundRepo) ByOrder(ctx context.Context, orderID string) ([]domain.Refund, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+refundColumns+` FROM payment_refunds
		  WHERE payment_id IN (SELECT id FROM payments WHERE order_id = $1)`, orderID)
	if err != nil {
		return nil, errstack.Wrap(err, "select refunds of order")
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByName[refundRow])
	if err != nil {
		return nil, errstack.Wrap(err, "select refunds of order")
	}

	refunds := make([]domain.Refund, len(found))
	for i, row := range found {
		refunds[i] = *row.toDomain()
	}
	return refunds, nil
}
