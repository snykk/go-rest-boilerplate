package postgres

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// ByID returns the payment with the given ID, a UUID, or domain.ErrPaymentNotFound.
func (r *PaymentRepo) ByID(ctx context.Context, id string) (*domain.Payment, error) {
	return queryPayment(ctx, r.db, "select payment",
		`SELECT `+paymentColumns+` FROM payments WHERE id = $1`, id)
}
