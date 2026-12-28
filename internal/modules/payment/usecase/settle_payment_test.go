package usecase_test

import (
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

const providerEventID = "evt_1"

// expectSeen makes the store say whether it had the provider's event.
func (f *fixture) expectSeen(seen bool) {
	f.webhooks.EXPECT().Seen(gomock.Any(), providerEventID).Return(seen, nil)
}

// expectPayment makes the store have payment for the intent, and update it.
func (f *fixture) expectPayment(payment *domain.Payment) {
	f.payments.EXPECT().ByIntent(gomock.Any(), intentID).Return(payment, nil)
	f.expectUpdate(payment)
}

// SettlePayment settles a processing payment once and announces what became of it. What changes nothing is no error,
// and an intent nobody knows is logged for the operator.
func TestSettlePayment(t *testing.T) {
	paid := usecase.Settlement{EventID: providerEventID, IntentID: intentID, Paid: true}
	declined := usecase.Settlement{EventID: providerEventID, IntentID: intentID, FailureReason: "card_declined"}
	succeeded := contract.PaymentSucceeded{
		EventID:   "id-1",
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Amount:    2250,
		Currency:  "USD",
	}
	failed := contract.PaymentFailed{
		EventID:   "id-1",
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Reason:    "card_declined",
	}
	tCases := []struct {
		name       string
		settlement usecase.Settlement
		mock       func(f *fixture)
		want       bool
		wantErr    error
		wantLog    string // the level of the record; "" means none
	}{
		{
			name:       "a payment that was paid",
			settlement: paid,
			mock: func(f *fixture) {
				f.expectSeen(false)
				f.expectPayment(paymentIn(domain.StateProcessing))
				f.events.EXPECT().Succeeded(gomock.Any(), succeeded).Return(nil)
			},
			want: true,
		},
		{
			name:       "a payment that failed",
			settlement: declined,
			mock: func(f *fixture) {
				f.expectSeen(false)
				f.expectPayment(paymentIn(domain.StateProcessing))
				f.events.EXPECT().Failed(gomock.Any(), failed).Return(nil)
			},
			want: true,
		},
		{name: "an event handled before", settlement: paid, mock: func(f *fixture) { f.expectSeen(true) }},
		{
			name:       "a payment settled before",
			settlement: declined,
			mock: func(f *fixture) {
				f.expectSeen(false)
				f.expectPayment(paymentIn(domain.StateSucceeded))
			},
			wantLog: "DEBUG",
		},
		{
			name:       "an intent of no payment",
			settlement: paid,
			mock: func(f *fixture) {
				f.expectSeen(false)
				f.payments.EXPECT().ByIntent(gomock.Any(), intentID).Return(nil, domain.ErrPaymentNotFound)
			},
			wantLog: "WARN",
		},
		{
			name:       "an event that cannot be recorded",
			settlement: paid,
			mock: func(f *fixture) {
				f.webhooks.EXPECT().Seen(gomock.Any(), providerEventID).Return(false, errStoreDown)
			},
			wantErr: errStoreDown,
		},
		{
			name:       "an announcement that cannot be stored",
			settlement: paid,
			mock: func(f *fixture) {
				f.expectSeen(false)
				f.expectPayment(paymentIn(domain.StateProcessing))
				f.events.EXPECT().Succeeded(gomock.Any(), succeeded).Return(errStoreDown)
			},
			wantErr: errStoreDown,
		},
		{
			name:       "a change that cannot be committed",
			settlement: paid,
			mock: func(f *fixture) {
				f.unit.fail = errStoreDown
				f.expectSeen(false)
				f.expectPayment(paymentIn(domain.StateProcessing))
				f.events.EXPECT().Succeeded(gomock.Any(), succeeded).Return(nil)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.SettlePayment(t.Context(), tc.settlement)

			if !errors.Is(err, tc.wantErr) || got != tc.want {
				t.Errorf("SettlePayment = %t, %v, want %t, %v", got, err, tc.want, tc.wantErr)
			}
			logs := f.logs.String()
			if tc.wantLog == "" && logs != "" || !strings.Contains(logs, tc.wantLog) {
				t.Errorf("logs = %s, want a record at %q", logs, tc.wantLog)
			}
		})
	}
}
