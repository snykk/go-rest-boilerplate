package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// expectOpen makes the order cost 2250 and the store answer a new payment of it with opened.
func (f *fixture) expectOpen(opened *domain.Payment, err error) {
	f.orders.EXPECT().Due(gomock.Any(), accountID, orderID).Return(usecase.Due{Amount: 2250, Currency: "USD"}, nil)
	f.payments.EXPECT().Open(gomock.Any(), domain.NewPayment(domain.Draft{
		ID:        "id-1",
		OrderID:   orderID,
		AccountID: accountID,
		Amount:    2250,
		Currency:  "USD",
	}, baseTime)).Return(opened, err)
}

// expectIntent makes the provider answer the payment's intent, whose request names the payment the store has.
func (f *fixture) expectIntent(err error) {
	intent := usecase.Intent{ID: intentID, ConfirmURL: confirmURL}
	if err != nil {
		intent = usecase.Intent{}
	}
	f.provider.EXPECT().CreateIntent(gomock.Any(), usecase.IntentRequest{
		PaymentID: paymentID,
		Amount:    2250,
		Currency:  "USD",
	}).Return(intent, err)
}

// StartPayment gives an order one payment the buyer can confirm: the one that waits already, the one a failure left
// unknown to the provider, or a new one.
func TestStartPayment(t *testing.T) {
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		wantErr error
	}{
		{
			name: "a payment the provider does not know yet",
			mock: func(f *fixture) {
				f.expectOpen(paymentIn(domain.StateCreated), nil)
				f.expectIntent(nil)
				f.expectUpdate(paymentIn(domain.StateCreated))
			},
		},
		{
			name: "a payment a request at the same time took to the provider",
			mock: func(f *fixture) {
				f.expectOpen(paymentIn(domain.StateCreated), nil)
				f.expectIntent(nil)
				f.expectUpdate(paymentIn(domain.StateProcessing))
			},
		},
		{
			name: "a payment that waits for the buyer",
			mock: func(f *fixture) { f.expectOpen(paymentIn(domain.StateProcessing), nil) },
		},
		{
			name:    "an order paid a moment ago",
			mock:    func(f *fixture) { f.expectOpen(paymentIn(domain.StateSucceeded), nil) },
			wantErr: domain.ErrOrderNotPayable,
		},
		{
			name: "an order that cannot be paid",
			mock: func(f *fixture) {
				f.orders.EXPECT().Due(gomock.Any(), accountID, orderID).Return(usecase.Due{}, domain.ErrOrderNotPayable)
			},
			wantErr: domain.ErrOrderNotPayable,
		},
		{
			name:    "a store that cannot open the payment",
			mock:    func(f *fixture) { f.expectOpen(nil, errStoreDown) },
			wantErr: errStoreDown,
		},
		{
			name: "a provider that cannot be reached",
			mock: func(f *fixture) {
				f.expectOpen(paymentIn(domain.StateCreated), nil)
				f.expectIntent(domain.ErrProviderUnavailable)
			},
			wantErr: domain.ErrProviderUnavailable,
		},
		{
			name: "a store that cannot keep the intent",
			mock: func(f *fixture) {
				f.expectOpen(paymentIn(domain.StateCreated), nil)
				f.expectIntent(nil)
				f.payments.EXPECT().Update(gomock.Any(), paymentID, gomock.Any()).Return(nil, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)
			want := viewIn(domain.StateProcessing)
			if tc.wantErr != nil {
				want = usecase.PaymentView{}
			}

			got, err := f.useCase.StartPayment(t.Context(), accountID, orderID)

			if !errors.Is(err, tc.wantErr) || got != want {
				t.Errorf("StartPayment = %+v, %v, want %+v, %v", got, err, want, tc.wantErr)
			}
		})
	}
}
