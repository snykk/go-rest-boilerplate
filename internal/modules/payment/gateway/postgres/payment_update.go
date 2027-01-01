package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Update applies change to the payment with the given ID and saves its state, its intent, its failure and its check time while
// it holds the payment's row lock; the rest of a payment never changes. It runs in a transaction of its own, or in a savepoint
// when the repository runs on a transaction. It returns the saved payment, domain.ErrPaymentNotFound, or change's error
// with nothing saved.
func (r *PaymentRepo) Update(
	ctx context.Context, id string, change func(payment *domain.Payment) error,
) (*domain.Payment, error) {
	var payment *domain.Payment
	err := database.InTransaction(ctx, r.db, "change payment", func(transaction pgx.Tx) error {
		var err error
		payment, err = queryPayment(ctx, transaction, "lock payment",
			`SELECT `+paymentColumns+` FROM payments WHERE id = $1 FOR UPDATE`, id)
		if err != nil {
			return err
		}
		if err := change(payment); err != nil {
			return err
		}

		saved := payment.Stored()
		_, err = transaction.Exec(ctx,
			`UPDATE payments SET state = $2, intent_id = $3, confirm_url = $4, failure_reason = $5, check_at = $6
			 WHERE id = $1`,
			id, saved.State, saved.IntentID, saved.ConfirmURL, saved.FailureReason, saved.CheckAt)
		if err != nil {
			return errstack.Wrap(err, "update payment")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return payment, nil
}
