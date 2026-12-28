package usecase_test

import (
	"errors"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// ListPayments returns an order's payments, those of a customer to the customer and every one to staff. None is an
// error, so a customer cannot tell another's order from one that does not exist.
func TestListPayments(t *testing.T) {
	customer, staff := usecase.Caller{AccountID: accountID}, usecase.Caller{AccountID: "staff-1", Staff: true}
	stored := []domain.Payment{*paymentIn(domain.StateProcessing), *paymentIn(domain.StateFailed)}
	views := []usecase.PaymentView{viewIn(domain.StateProcessing), viewIn(domain.StateFailed)}
	tCases := []struct {
		name        string
		caller      usecase.Caller
		wantAccount string
		stored      []domain.Payment
		err         error
		want        []usecase.PaymentView
		wantErr     error
	}{
		{name: "to the customer", caller: customer, wantAccount: accountID, stored: stored, want: views},
		{name: "to staff", caller: staff, stored: stored, want: views},
		{name: "none", caller: customer, wantAccount: accountID, wantErr: domain.ErrPaymentNotFound},
		{name: "a store failure", caller: staff, err: errStoreDown, wantErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.payments.EXPECT().ByOrder(gomock.Any(), orderID, tc.wantAccount).Return(tc.stored, tc.err)

			got, err := f.useCase.ListPayments(t.Context(), tc.caller, orderID)

			if !errors.Is(err, tc.wantErr) || !slices.Equal(got, tc.want) {
				t.Errorf("ListPayments = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
