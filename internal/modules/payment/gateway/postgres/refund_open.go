package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// Open inserts refund unless its payment has one, and returns the refund the payment now has. The unique payment_id
// decides it, so of concurrent refunds of one payment a single one is stored and all get it.
func (r *RefundRepo) Open(ctx context.Context, refund *domain.Refund) (*domain.Refund, error) {
	stored := refund.Stored()
	return queryRefund(ctx, r.db, "open refund",
		`INSERT INTO payment_refunds (`+refundColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (payment_id) DO UPDATE SET payment_id = payment_refunds.payment_id
		 RETURNING `+refundColumns,
		stored.ID, stored.PaymentID, stored.Amount, stored.Currency, stored.Reason, stored.State, stored.ProviderID,
		stored.FailureReason, stored.CreatedAt)
}
