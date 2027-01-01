package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// reconcileBatch is the most payments one ReconcilePayments asks the provider about.
const reconcileBatch = 50

// Reconciled counts the payments one ReconcilePayments settled.
type Reconciled struct {
	Succeeded int
	Failed    int
}

// ReconcilePayments asks the provider about the processing payments whose time to be asked about has come, 50 of them
// at most, settles each that was paid or failed there as SettlePayment does, and returns how many it settled. A payment
// is asked about again later, and ever more rarely as it ages, whatever comes of this time; one the provider does not
// know is logged at WARN. A payment that fails does not stop the others; the errors are returned joined, with ctx's when
// it ended before all were asked about.
func (u *PaymentUsecase) ReconcilePayments(ctx context.Context) (Reconciled, error) {
	paymentIDs, err := u.deps.Payments.Unsettled(ctx, u.deps.Clock.Now(), reconcileBatch)
	if err != nil {
		return Reconciled{}, err
	}

	var reconciled Reconciled
	var failures []error
	for _, paymentID := range paymentIDs {
		if ctx.Err() != nil {
			failures = append(failures, ctx.Err())
			break
		}
		state, err := u.reconcile(ctx, paymentID)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		switch state {
		case domain.StateSucceeded:
			reconciled.Succeeded++
		case domain.StateFailed:
			reconciled.Failed++
		}
	}
	return reconciled, errors.Join(failures...)
}

// reconcile asks the provider about the payment and returns the state it settled it in, or StateProcessing when it did
// not.
func (u *PaymentUsecase) reconcile(ctx context.Context, paymentID string) (domain.State, error) {
	payment, err := u.deps.Payments.Update(ctx, paymentID, func(payment *domain.Payment) error {
		return payment.Postpone(u.deps.Clock.Now(), u.deps.ReconcileAfter)
	})
	if errors.Is(err, domain.ErrInvalidTransition) {
		return domain.StateProcessing, nil
	}
	if err != nil {
		return domain.StateProcessing, err
	}

	intentID := payment.Stored().IntentID
	outcome, err := u.deps.Provider.Intent(ctx, intentID)
	if errors.Is(err, domain.ErrIntentNotFound) {
		u.deps.Log.WarnContext(ctx, "provider does not know the payment",
			slog.String("payment_id", paymentID), slog.String("intent_id", intentID))
		return domain.StateProcessing, nil
	}
	if err != nil || !outcome.Settled {
		return domain.StateProcessing, err
	}

	settlement := Settlement{IntentID: intentID, Paid: outcome.Paid, FailureReason: outcome.FailureReason}
	state := domain.StateProcessing
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		settled, err := u.settle(ctx, repositories, settlement)
		if err != nil {
			return err
		}
		state = settled.State
		return nil
	})
	if errors.Is(err, domain.ErrInvalidTransition) {
		return domain.StateProcessing, nil
	}
	if err != nil {
		return domain.StateProcessing, err
	}
	return state, nil
}
