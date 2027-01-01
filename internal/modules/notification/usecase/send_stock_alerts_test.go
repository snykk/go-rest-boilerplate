package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
)

// grace is another customer, whose account is account-2.
var grace = domain.Customer{Name: "Grace", Email: "grace@example.com"}

// dueAlert is an alert of the account for the product, which became available at availableAt.
func dueAlert(accountID, productID string, availableAt time.Time) domain.Alert {
	return domain.Alert{
		AccountID:   accountID,
		ProductID:   productID,
		CreatedAt:   availableAt.Add(-time.Hour),
		AvailableAt: availableAt,
	}
}

// expectAlerts makes alerts due, and the store sell a mug but nothing else.
func (f *fixture) expectAlerts(alerts ...domain.Alert) {
	productIDs := make([]string, len(alerts))
	for i, alert := range alerts {
		productIDs[i] = alert.ProductID
	}
	f.alerts.EXPECT().Claim(gomock.Any(), baseTime, baseTime.Add(5*time.Minute), 100).Return(alerts, nil)
	f.products.EXPECT().Names(gomock.Any(), productIDs).Return(map[string]string{"mug": "Mug"}, nil)
}

// SendStockAlerts sends each alert that is due and then removes it, and removes one that no email can or should tell
// of any more. One that fails keeps its alert, for a later try, and does not stop the next.
func TestSendStockAlerts(t *testing.T) {
	justNow := baseTime.Add(-time.Minute)
	emailed := func(f *fixture, accountID string, customer domain.Customer, err error) {
		f.customers.EXPECT().Customer(gomock.Any(), accountID).Return(customer, nil)
		f.mail.EXPECT().BackInStock(gomock.Any(), customer, "Mug").Return(err)
	}
	removed := func(f *fixture, accountID, productID string, err error) {
		f.alerts.EXPECT().Delete(gomock.Any(), accountID, productID).Return(err)
	}
	tCases := []struct {
		name       string
		mock       func(f *fixture)
		want       int
		wantErr    error
		wantLogged string
	}{
		{
			name: "nobody waits",
			mock: func(f *fixture) {
				f.alerts.EXPECT().Claim(gomock.Any(), baseTime, gomock.Any(), 100).Return(nil, nil)
			},
		},
		{
			name: "two customers wait for one product",
			mock: func(f *fixture) {
				f.expectAlerts(dueAlert(accountID, "mug", justNow), dueAlert("account-2", "mug", justNow))
				emailed(f, accountID, ada, nil)
				removed(f, accountID, "mug", nil)
				emailed(f, "account-2", grace, nil)
				removed(f, "account-2", "mug", nil)
			},
			want: 2,
		},
		{
			name: "one that cannot be sent stays and the next is sent",
			mock: func(f *fixture) {
				f.expectAlerts(dueAlert(accountID, "mug", justNow), dueAlert("account-2", "mug", justNow))
				emailed(f, accountID, ada, errDown)
				emailed(f, "account-2", grace, nil)
				removed(f, "account-2", "mug", nil)
			},
			want:    1,
			wantErr: errDown,
		},
		{
			name: "one that is sent but not removed is an error",
			mock: func(f *fixture) {
				f.expectAlerts(dueAlert(accountID, "mug", justNow))
				emailed(f, accountID, ada, nil)
				removed(f, accountID, "mug", errDown)
			},
			want:    1,
			wantErr: errDown,
		},
		{
			name: "one that is a day old is dropped",
			mock: func(f *fixture) {
				f.expectAlerts(dueAlert(accountID, "mug", baseTime.Add(-25*time.Hour)))
				removed(f, accountID, "mug", nil)
			},
			wantLogged: `"msg":"stock alert dropped","account_id":"account-1","product_id":"mug"`,
		},
		{
			name: "one for a product no longer sold is removed",
			mock: func(f *fixture) {
				f.expectAlerts(dueAlert(accountID, "bowl", justNow))
				removed(f, accountID, "bowl", nil)
			},
		},
		{
			name: "one of an account that does not exist is removed",
			mock: func(f *fixture) {
				f.expectAlerts(dueAlert(accountID, "mug", justNow))
				f.customers.EXPECT().Customer(gomock.Any(), accountID).
					Return(domain.Customer{}, domain.ErrCustomerNotFound)
				removed(f, accountID, "mug", nil)
			},
			wantLogged: `"msg":"account not found, email not sent","account_id":"account-1"`,
		},
		{
			name: "an account store that fails leaves the alert",
			mock: func(f *fixture) {
				f.expectAlerts(dueAlert(accountID, "mug", justNow))
				f.customers.EXPECT().Customer(gomock.Any(), accountID).Return(domain.Customer{}, errDown)
			},
			wantErr: errDown,
		},
		{
			name: "a catalog that fails leaves the alerts",
			mock: func(f *fixture) {
				f.alerts.EXPECT().Claim(gomock.Any(), baseTime, gomock.Any(), 100).
					Return([]domain.Alert{dueAlert(accountID, "mug", justNow)}, nil)
				f.products.EXPECT().Names(gomock.Any(), []string{"mug"}).Return(nil, errDown)
			},
			wantErr: errDown,
		},
		{
			name: "a store that fails passes through",
			mock: func(f *fixture) {
				f.alerts.EXPECT().Claim(gomock.Any(), baseTime, gomock.Any(), 100).Return(nil, errDown)
			},
			wantErr: errDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCases.SendStockAlerts(t.Context())

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("SendStockAlerts = %d, %v, want %d, %v", got, err, tc.want, tc.wantErr)
			}
			f.wantLogged(t, tc.wantLogged)
		})
	}
}

// SendStockAlerts stops before the next alert once its context has ended, and leaves that one for a later try.
func TestSendStockAlertsStops(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	f.expectAlerts(dueAlert(accountID, "mug", baseTime), dueAlert("account-2", "mug", baseTime))
	f.customers.EXPECT().Customer(gomock.Any(), accountID).Return(ada, nil)
	f.mail.EXPECT().BackInStock(gomock.Any(), ada, "Mug").Return(nil)
	f.alerts.EXPECT().Delete(gomock.Any(), accountID, "mug").
		DoAndReturn(func(context.Context, string, string) error {
			cancel()
			return nil
		})

	got, err := f.useCases.SendStockAlerts(ctx)

	if got != 1 || !errors.Is(err, context.Canceled) {
		t.Errorf("SendStockAlerts = %d, %v, want 1, %v", got, err, context.Canceled)
	}
}

// SendStockAlerts removes an alert whose email was sent, within a limit of its own, also when its context ended
// meanwhile, so that the customer does not get the email twice.
func TestSendStockAlertsRemovesSentAlert(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	f.expectAlerts(dueAlert(accountID, "mug", baseTime))
	f.customers.EXPECT().Customer(gomock.Any(), accountID).Return(ada, nil)
	f.mail.EXPECT().BackInStock(gomock.Any(), ada, "Mug").
		DoAndReturn(func(context.Context, domain.Customer, string) error {
			cancel()
			return nil
		})
	f.alerts.EXPECT().Delete(gomock.Any(), accountID, "mug").
		DoAndReturn(func(ctx context.Context, _, _ string) error {
			if _, limited := ctx.Deadline(); !limited {
				t.Error("Delete has no deadline, want one")
			}
			return ctx.Err()
		})

	got, err := f.useCases.SendStockAlerts(ctx)

	if got != 1 || err != nil {
		t.Errorf("SendStockAlerts = %d, %v, want 1, nil", got, err)
	}
}
