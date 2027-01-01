package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
)

// SendOrderShipment emails the customer how to follow their order, and records the event once the mail server took the
// email. A recorded event sends nothing, and an event of an unknown account is done with.
func TestNotificationUsecaseSendOrderShipment(t *testing.T) {
	event := usecase.OrderShipped{ID: eventID, OrderID: orderID, AccountID: accountID, Tracking: "JNE 0042"}
	told := domain.ShippedOrder{ID: orderID, Tracking: "JNE 0042"}
	tCases := []struct {
		name       string
		mock       func(f *fixture)
		want       error
		wantLogged string
	}{
		{
			name: "a new event",
			mock: func(f *fixture) {
				f.expectCustomer()
				sent := f.mail.EXPECT().OrderShipment(gomock.Any(), ada, told).Return(nil)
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
				f.expectCustomer()
				f.mail.EXPECT().OrderShipment(gomock.Any(), ada, told).Return(errDown)
			},
			want: errDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			if err := f.useCases.SendOrderShipment(t.Context(), event); !errors.Is(err, tc.want) {
				t.Errorf("SendOrderShipment = %v, want %v", err, tc.want)
			}
			f.wantLogged(t, tc.wantLogged)
		})
	}
}
