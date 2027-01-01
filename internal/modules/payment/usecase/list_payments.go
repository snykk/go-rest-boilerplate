package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// ListPayments returns the payments of an order that the caller may see with their refunds, newest first. It returns
// domain.ErrPaymentNotFound when there are none, as for an unknown order and, to a customer, for another account's, and
// the store's error when it fails.
func (u *PaymentUsecase) ListPayments(ctx context.Context, caller Caller, orderID string) ([]PaymentView, error) {
	accountID := caller.AccountID
	if caller.Staff {
		accountID = ""
	}
	payments, err := u.deps.Payments.ByOrder(ctx, orderID, accountID)
	if err != nil {
		return nil, err
	}
	if len(payments) == 0 {
		return nil, domain.ErrPaymentNotFound
	}

	refunds, err := u.deps.Refunds.ByOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}

	refundOf := make(map[string]*RefundView, len(refunds))
	for i := range refunds {
		stored := refunds[i].Stored()
		refundOf[stored.PaymentID] = &RefundView{
			ID:        stored.ID,
			State:     stored.State,
			Amount:    stored.Amount,
			CreatedAt: stored.CreatedAt,
		}
	}
	views := make([]PaymentView, len(payments))
	for i := range payments {
		views[i] = viewOf(&payments[i])
		views[i].Refund = refundOf[views[i].ID]
	}
	return views, nil
}
