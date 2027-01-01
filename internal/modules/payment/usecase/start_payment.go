package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// StartPayment returns the payment with which the account can pay its order, ready for the buyer to confirm at the
// provider. An order has one payment at a time: the one that waits for the buyer is returned again, one the provider
// was not told of before a failure is taken up where it stopped, and only a failed one is followed by a new one.
//
// It returns domain.ErrOrderNotFound for an unknown order and for another account's, domain.ErrOrderNotPayable for one
// that was paid or cancelled or whose time ran out, domain.ErrProviderUnavailable when the provider cannot take the
// payment now, and the error of the store or of another module when it fails.
func (u *PaymentUsecase) StartPayment(ctx context.Context, accountID, orderID string) (PaymentView, error) {
	due, err := u.deps.Orders.Due(ctx, accountID, orderID)
	if err != nil {
		return PaymentView{}, err
	}
	payment, err := u.deps.Payments.Open(ctx, domain.NewPayment(domain.Draft{
		ID:        u.deps.IDs.NewID(),
		OrderID:   orderID,
		AccountID: accountID,
		Amount:    due.Amount,
		Currency:  due.Currency,
	}, u.deps.Clock.Now()))
	if err != nil {
		return PaymentView{}, err
	}

	opened := payment.Stored()
	switch opened.State {
	case domain.StateProcessing:
		return viewOf(payment), nil
	case domain.StateSucceeded:
		return PaymentView{}, domain.ErrOrderNotPayable
	}
	intent, err := u.deps.Provider.CreateIntent(ctx, IntentRequest{
		PaymentID: opened.ID,
		Amount:    opened.Amount,
		Currency:  opened.Currency,
	})
	if err != nil {
		return PaymentView{}, err
	}
	payment, err = u.deps.Payments.Update(ctx, opened.ID, func(payment *domain.Payment) error {
		return payment.Process(intent.ID, intent.ConfirmURL, u.deps.Clock.Now().Add(u.deps.ReconcileAfter))
	})
	if err != nil {
		return PaymentView{}, err
	}
	return viewOf(payment), nil
}
