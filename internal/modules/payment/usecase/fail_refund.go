package usecase

import (
	"context"
	"errors"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// FailRefund gives the refund of input's payment up for failureReason and announces it, both or neither, and reports
// whether it did. A refund that succeeded or was given up before does not change. A payment that is unknown or cannot be
// refunded has no refund to give up: it is logged at WARN. It returns the store's error when it fails.
func (u *PaymentUsecase) FailRefund(ctx context.Context, input RefundInput, failureReason string) (failed bool, err error) {
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		payment, refund, err := u.openRefund(ctx, repositories, input)
		if err != nil {
			return err
		}
		_, err = repositories.Refunds.Update(ctx, refund.ID, func(refund *domain.Refund) error {
			return refund.Fail(failureReason)
		})
		if err != nil {
			return err
		}
		return repositories.Events.RefundFailed(ctx, contract.RefundFailed{
			EventID:   u.deps.IDs.NewID(),
			RefundID:  refund.ID,
			PaymentID: payment.ID,
			OrderID:   payment.OrderID,
			At:        u.deps.Clock.Now(),
			Amount:    refund.Amount,
			Currency:  refund.Currency,
			Reason:    failureReason,
		})
	})

	switch {
	case errors.Is(err, domain.ErrPaymentNotFound), errors.Is(err, domain.ErrNotRefundable):
		u.deps.Log.WarnContext(ctx, "refund of a payment that cannot be refunded given up",
			slog.String("payment_id", input.PaymentID), slog.String("cause", err.Error()))
		return false, nil
	case errors.Is(err, domain.ErrInvalidTransition):
		return false, nil
	}
	return err == nil, err
}
