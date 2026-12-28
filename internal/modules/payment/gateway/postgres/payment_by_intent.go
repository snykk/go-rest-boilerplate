package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// ByIntent returns the payment with the provider's intent ID, or domain.ErrPaymentNotFound, as for an empty ID.
func (r *PaymentRepo) ByIntent(ctx context.Context, intentID string) (*domain.Payment, error) {
	return queryPayment(ctx, r.db, "select payment by intent",
		`SELECT `+paymentColumns+` FROM payments WHERE intent_id = $1 AND intent_id <> ''`, intentID)
}
