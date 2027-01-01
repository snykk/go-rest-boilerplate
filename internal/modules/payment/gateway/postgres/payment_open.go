package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// Open inserts payment unless its order has one that has not failed, and returns the payment the order now has. The
// partial unique index payments_order_id_active_key decides it, so of concurrent payments of one order a single one is
// stored and all get it.
func (r *PaymentRepo) Open(ctx context.Context, payment *domain.Payment) (*domain.Payment, error) {
	stored := payment.Stored()
	return queryPayment(ctx, r.db, "open payment",
		`INSERT INTO payments (`+paymentColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		 ON CONFLICT (order_id) WHERE state <> 'failed' DO UPDATE SET order_id = payments.order_id
		 RETURNING `+paymentColumns,
		stored.ID, stored.OrderID, stored.AccountID, stored.Amount, stored.Currency, stored.State, stored.IntentID,
		stored.ConfirmURL, stored.FailureReason, stored.CreatedAt, stored.CheckAt)
}
