package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Update applies change to the refund with the given ID and saves its state, the provider's name for it and its failure
// while it holds the refund's row lock; the rest of a refund never changes. It runs in a transaction of its own, or in a
// savepoint when the repository runs on a transaction. It returns the saved refund, or change's error with nothing saved.
func (r *RefundRepo) Update(
	ctx context.Context, id string, change func(refund *domain.Refund) error,
) (*domain.Refund, error) {
	var refund *domain.Refund
	err := database.InTransaction(ctx, r.db, "change refund", func(transaction pgx.Tx) error {
		var err error
		refund, err = queryRefund(ctx, transaction, "lock refund",
			`SELECT `+refundColumns+` FROM payment_refunds WHERE id = $1 FOR UPDATE`, id)
		if err != nil {
			return err
		}
		if err := change(refund); err != nil {
			return err
		}

		saved := refund.Stored()
		_, err = transaction.Exec(ctx,
			`UPDATE payment_refunds SET state = $2, provider_id = $3, failure_reason = $4 WHERE id = $1`,
			id, saved.State, saved.ProviderID, saved.FailureReason)
		if err != nil {
			return errstack.Wrap(err, "update refund")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return refund, nil
}
