package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// Settlement is the provider's word on what became of a payment. EventID names the event that brought it.
type Settlement struct {
	EventID  string
	IntentID string
	Paid     bool
	// FailureReason is why a payment that was not paid failed.
	FailureReason string
}

// SettlePayment settles a processing payment as the provider says and announces it, both or neither, and reports
// whether it did. An event handled before, a payment settled before and an intent of no payment change nothing; the
// last is logged, since the provider and the store then disagree. It returns the store's error when it fails.
func (u *PaymentUsecase) SettlePayment(ctx context.Context, settlement Settlement) (settled bool, err error) {
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.WebhookEvents.Seen(ctx, settlement.EventID)
		if err != nil || seen {
			return err
		}
		if _, err := u.settle(ctx, repositories, settlement); err != nil {
			return err
		}
		settled = true
		return nil
	})

	attrs := []any{slog.String("intent_id", settlement.IntentID), slog.String("provider_event_id", settlement.EventID)}
	switch {
	case errors.Is(err, domain.ErrPaymentNotFound):
		u.deps.Log.WarnContext(ctx, "settlement of an unknown payment ignored", attrs...)
		return false, nil
	case errors.Is(err, domain.ErrInvalidTransition):
		u.deps.Log.DebugContext(ctx, "settlement of a settled payment ignored", attrs...)
		return false, nil
	case err != nil:
		return false, err
	}
	return settled, nil
}

// settle settles the processing payment of settlement's intent, announces it, and returns it as it is stored. It
// returns domain.ErrPaymentNotFound for an intent of no payment and domain.ErrInvalidTransition for a payment settled
// before.
func (u *PaymentUsecase) settle(
	ctx context.Context, repositories Repositories, settlement Settlement,
) (domain.PaymentStored, error) {
	payment, err := repositories.Payments.ByIntent(ctx, settlement.IntentID)
	if err != nil {
		return domain.PaymentStored{}, err
	}
	payment, err = repositories.Payments.Update(ctx, payment.Stored().ID, settlement.apply)
	if err != nil {
		return domain.PaymentStored{}, err
	}
	return payment.Stored(), u.announce(ctx, repositories.Events, payment.Stored())
}

func (s Settlement) apply(payment *domain.Payment) error {
	if s.Paid {
		return payment.Succeed()
	}
	return payment.Fail(s.FailureReason)
}

func (u *PaymentUsecase) announce(ctx context.Context, events Events, payment domain.PaymentStored) error {
	if payment.State == domain.StateSucceeded {
		return events.Succeeded(ctx, contract.PaymentSucceeded{
			EventID:   u.deps.IDs.NewID(),
			PaymentID: payment.ID,
			OrderID:   payment.OrderID,
			At:        u.deps.Clock.Now(),
			Amount:    payment.Amount,
			Currency:  payment.Currency,
		})
	}
	return events.Failed(ctx, contract.PaymentFailed{
		EventID:   u.deps.IDs.NewID(),
		PaymentID: payment.ID,
		OrderID:   payment.OrderID,
		At:        u.deps.Clock.Now(),
		Reason:    payment.FailureReason,
	})
}
