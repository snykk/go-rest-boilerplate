package usecase

import (
	"context"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// RefundInput asks for money of a payment to go back to the buyer. Amount is in the minor unit of the payment's
// currency.
type RefundInput struct {
	PaymentID string
	Amount    int64
	// Reason is why, as the order module names it.
	Reason string
}

// RefundPayment gives the money of a payment back at the provider and announces it, and reports whether it did. A payment
// has one refund: asked for again, it is taken up where it stopped, also after it was given up, and changes nothing once
// it has succeeded. The provider makes it once however often it is asked.
//
// It returns domain.ErrPaymentNotFound, domain.ErrNotRefundable for a payment that was not paid or for more than was,
// domain.ErrProviderUnavailable and domain.ErrRefundRefused as Provider.Refund does, and the store's error when it fails.
func (u *PaymentUsecase) RefundPayment(ctx context.Context, input RefundInput) (refunded bool, err error) {
	var payment domain.PaymentStored
	var refund domain.RefundStored
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) (err error) {
		payment, refund, err = u.openRefund(ctx, repositories, input)
		return err
	})
	if err != nil || refund.State == domain.RefundSucceeded {
		return false, err
	}

	providerID, err := u.deps.Provider.Refund(ctx, RefundRequest{
		RefundID: refund.ID,
		IntentID: payment.IntentID,
		Amount:   refund.Amount,
	})
	if err != nil {
		return false, err
	}
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		_, err := repositories.Refunds.Update(ctx, refund.ID, func(refund *domain.Refund) error {
			return refund.Succeed(providerID)
		})
		if err != nil {
			return err
		}
		return repositories.Events.RefundSucceeded(ctx, contract.RefundSucceeded{
			EventID:   u.deps.IDs.NewID(),
			RefundID:  refund.ID,
			PaymentID: payment.ID,
			OrderID:   payment.OrderID,
			At:        u.deps.Clock.Now(),
			Amount:    refund.Amount,
			Currency:  refund.Currency,
		})
	})
	if errors.Is(err, domain.ErrInvalidTransition) {
		return false, nil
	}
	return err == nil, err
}

// openRefund returns the payment input names and its refund, a new one unless it has one.
func (u *PaymentUsecase) openRefund(
	ctx context.Context, repositories Repositories, input RefundInput,
) (domain.PaymentStored, domain.RefundStored, error) {
	payment, err := repositories.Payments.ByID(ctx, input.PaymentID)
	if err != nil {
		return domain.PaymentStored{}, domain.RefundStored{}, err
	}
	refund, err := payment.Refund(u.deps.IDs.NewID(), input.Amount, input.Reason, u.deps.Clock.Now())
	if err != nil {
		return domain.PaymentStored{}, domain.RefundStored{}, err
	}
	refund, err = repositories.Refunds.Open(ctx, refund)
	if err != nil {
		return domain.PaymentStored{}, domain.RefundStored{}, err
	}
	return payment.Stored(), refund.Stored(), nil
}
