package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

// SendOrderDelivery emails the customer what was delivered, by name, and records the event once the mail server took
// the email. A recorded event sends nothing, and an event of an unknown account is done with.
func TestNotificationUsecaseSendOrderDelivery(t *testing.T) {
	event := usecase.OrderDelivered{
		ID:         eventID,
		OrderID:    orderID,
		AccountID:  accountID,
		ProductIDs: []string{"mug", "bowl"},
	}
	told := domain.DeliveredOrder{ID: orderID, Products: []string{"Mug", "A product no longer sold"}}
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
				sent := f.mail.EXPECT().OrderDelivery(gomock.Any(), ada, told).Return(nil)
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
				f.mail.EXPECT().OrderDelivery(gomock.Any(), ada, told).Return(errDown)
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
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.useCases.SendOrderDelivery(t.Context(), event); !errors.Is(err, tc.want) {
				t.Errorf("SendOrderDelivery = %v, want %v", err, tc.want)
			}
			f.wantLogged(t, tc.wantLogged)
		})
	}
}
