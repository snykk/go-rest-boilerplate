package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

// SendOrderConfirmation emails the customer the order with its products by name, and records the event once the mail
// server took the email: an email that fails is not recorded, so the event sends it later. A recorded event sends
// nothing, and an event of an unknown account is done with.
func TestNotificationUsecaseSendOrderConfirmation(t *testing.T) {
	event := usecase.OrderPaid{
		ID:        eventID,
		OrderID:   orderID,
		AccountID: accountID,
		Lines: []usecase.OrderedLine{
			{ProductID: "mug", Quantity: 2, UnitPrice: 1250},
			{ProductID: "bowl", Quantity: 1, UnitPrice: 500},
		},
		Subtotal: 3000,
		Discount: 300,
		Total:    2700,
		Currency: "USD",
	}
	confirmed := domain.PaidOrder{
		ID: orderID,
		Lines: []domain.Line{
			{Product: "Mug", Quantity: 2, UnitPrice: 1250},
			{Product: "A product no longer sold", Quantity: 1, UnitPrice: 500},
		},
		Subtotal: 3000,
		Discount: 300,
		Total:    2700,
		Currency: "USD",
	}
	named := func(f *fixture) {
		f.expectCustomer()
		f.products.EXPECT().Names(gomock.Any(), []string{"mug", "bowl"}).Return(map[string]string{"mug": "Mug"}, nil)
	}
	tCases := []struct {
		name       string
		mock       func(f *fixture)
		want       error
		wantLogged string
	}{
		{
			name: "a new event",
			mock: func(f *fixture) {
				named(f)
				sent := f.mail.EXPECT().OrderConfirmation(gomock.Any(), ada, confirmed).Return(nil)
				f.inbox.EXPECT().Record(gomock.Any(), eventID).Return(nil).After(sent)
			},
		},
		{
			name: "an event handled before",
			mock: func(f *fixture) { f.inbox.EXPECT().Handled(gomock.Any(), eventID).Return(true, nil) },
		},
		{
			name: "an unknown account",
			mock: func(f *fixture) {
				f.inbox.EXPECT().Handled(gomock.Any(), eventID).Return(false, nil)
				f.customers.EXPECT().Customer(gomock.Any(), accountID).Return(domain.Customer{}, domain.ErrCustomerNotFound)
			},
			wantLogged: "account not found, email not sent",
		},
		{
			name: "an email that is not sent",
			mock: func(f *fixture) {
				named(f)
				f.mail.EXPECT().OrderConfirmation(gomock.Any(), ada, confirmed).Return(errDown)
			},
			want: errDown,
		},
		{
			name: "an event that cannot be recorded",
			mock: func(f *fixture) {
				named(f)
				f.mail.EXPECT().OrderConfirmation(gomock.Any(), ada, confirmed).Return(nil)
				f.inbox.EXPECT().Record(gomock.Any(), eventID).Return(errDown)
			},
			want: errDown,
		},
		{
			name: "a catalog that fails",
			mock: func(f *fixture) {
				f.expectCustomer()
				f.products.EXPECT().Names(gomock.Any(), gomock.Any()).Return(nil, errDown)
			},
			want: errDown,
		},
		{
			name: "an account store that fails",
			mock: func(f *fixture) {
				f.inbox.EXPECT().Handled(gomock.Any(), eventID).Return(false, nil)
				f.customers.EXPECT().Customer(gomock.Any(), accountID).Return(domain.Customer{}, errDown)
			},
			want: errDown,
		},
		{
			name: "an inbox that fails",
			mock: func(f *fixture) { f.inbox.EXPECT().Handled(gomock.Any(), eventID).Return(false, errDown) },
			want: errDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.useCases.SendOrderConfirmation(t.Context(), event); !errors.Is(err, tc.want) {
				t.Errorf("SendOrderConfirmation = %v, want %v", err, tc.want)
			}
			f.wantLogged(t, tc.wantLogged)
		})
	}
}
