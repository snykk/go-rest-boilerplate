package usecase_test

import (
	"errors"
	"reflect"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// ListPayments returns an order's payments, each with its refund, those of a customer to the customer and every one to staff. None is an
// error, so a customer cannot tell another's order from one that does not exist.
func TestListPayments(t *testing.T) {
	customer, staff := usecase.Caller{AccountID: accountID}, usecase.Caller{AccountID: "staff-1", Staff: true}
	first := paymentIn(domain.StateFailed).Stored()
	first.ID = "payment-0"
	stored := []domain.Payment{*paymentIn(domain.StateSucceeded), *domain.RestorePayment(first)}
	views := []usecase.PaymentView{viewIn(domain.StateSucceeded), viewIn(domain.StateFailed)}
	views[0].Refund = &usecase.RefundView{ID: refundID, State: domain.RefundPending, Amount: 2250, CreatedAt: baseTime}
	views[1].ID = first.ID
	tCases := []struct {
		name        string
		caller      usecase.Caller
		wantAccount string
		stored      []domain.Payment
		err         error
		refundsErr  error
		want        []usecase.PaymentView
		wantErr     error
	}{
		{name: "to the customer", caller: customer, wantAccount: accountID, stored: stored, want: views},
		{name: "to staff", caller: staff, stored: stored, want: views},
		{name: "none", caller: customer, wantAccount: accountID, wantErr: domain.ErrPaymentNotFound},
		{name: "a store failure", caller: staff, err: errStoreDown, wantErr: errStoreDown},
		{name: "a store that has lost the refunds", caller: staff, stored: stored, refundsErr: errStoreDown, wantErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.payments.EXPECT().ByOrder(gomock.Any(), orderID, tc.wantAccount).Return(tc.stored, tc.err)
			if len(tc.stored) > 0 {
				refunds := []domain.Refund{*refundIn(domain.RefundPending)}
				f.refunds.EXPECT().ByOrder(gomock.Any(), orderID).Return(refunds, tc.refundsErr)
			}

			got, err := f.useCase.ListPayments(t.Context(), tc.caller, orderID)

			if !errors.Is(err, tc.wantErr) || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ListPayments = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
