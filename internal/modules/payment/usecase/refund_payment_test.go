package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

const refundID = "refund-1"

// refundInput asks for all of the account's payment back.
var refundInput = usecase.RefundInput{PaymentID: paymentID, Amount: 2250, Reason: "order_cancelled"}

// refundIn is the refund of all of the account's payment, in state.
func refundIn(state domain.RefundState) *domain.Refund {
	return domain.RestoreRefund(domain.RefundStored{
		ID:        refundID,
		PaymentID: paymentID,
		Amount:    2250,
		Currency:  "USD",
		Reason:    "order_cancelled",
		State:     state,
		CreatedAt: baseTime,
	})
}

// expectOpenRefund makes the store have the account's payment, paid, and answer a new refund of it with opened.
func (f *fixture) expectOpenRefund(opened *domain.Refund) *gomock.Call {
	f.payments.EXPECT().ByID(gomock.Any(), paymentID).Return(paymentIn(domain.StateSucceeded), nil)
	stored := refundIn(domain.RefundPending).Stored()
	stored.ID = "id-1"
	return f.refunds.EXPECT().Open(gomock.Any(), domain.RestoreRefund(stored)).Return(opened, nil)
}

// expectProviderRefund makes the provider answer the stored refund's request, once it is stored.
func (f *fixture) expectProviderRefund(stored *gomock.Call, err error) {
	providerID := "re_1"
	if err != nil {
		providerID = ""
	}
	f.provider.EXPECT().Refund(gomock.Any(), usecase.RefundRequest{
		RefundID: refundID,
		IntentID: intentID,
		Amount:   2250,
	}).Return(providerID, err).After(stored)
}

// expectUpdateRefund makes the store keep refund and apply the change it is given to it, as a repository does.
func (f *fixture) expectUpdateRefund(refund *domain.Refund) {
	f.refunds.EXPECT().Update(gomock.Any(), refundID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, change func(refund *domain.Refund) error) (*domain.Refund, error) {
			if err := change(refund); err != nil {
				return nil, err
			}
			return refund, nil
		})
}

// RefundPayment stores the refund, has the provider make it under the refund's ID and announces it. A refund that a
// failure left halfway is taken up again, and one that was made changes nothing.
func TestRefundPayment(t *testing.T) {
	announced := contract.RefundSucceeded{
		EventID:   "id-2",
		RefundID:  refundID,
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Amount:    2250,
		Currency:  "USD",
	}
	refunded := func(from domain.RefundState) func(f *fixture) {
		return func(f *fixture) {
			f.expectProviderRefund(f.expectOpenRefund(refundIn(from)), nil)
			f.expectUpdateRefund(refundIn(from))
			f.events.EXPECT().RefundSucceeded(gomock.Any(), announced).Return(nil)
		}
	}
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    bool
		wantErr error
	}{
		{name: "a refund not made yet", mock: refunded(domain.RefundPending), want: true},
		{name: "a refund given up before", mock: refunded(domain.RefundFailed), want: true},
		{
			name: "a refund made before",
			mock: func(f *fixture) { f.expectOpenRefund(refundIn(domain.RefundSucceeded)) },
		},
		{
			name: "a refund another process makes at the same time",
			mock: func(f *fixture) {
				f.expectProviderRefund(f.expectOpenRefund(refundIn(domain.RefundPending)), nil)
				f.expectUpdateRefund(refundIn(domain.RefundSucceeded))
			},
		},
		{
			name: "a provider that cannot be reached",
			mock: func(f *fixture) {
				f.expectProviderRefund(f.expectOpenRefund(refundIn(domain.RefundPending)), domain.ErrProviderUnavailable)
			},
			wantErr: domain.ErrProviderUnavailable,
		},
		{
			name: "a payment that was not paid",
			mock: func(f *fixture) {
				f.payments.EXPECT().ByID(gomock.Any(), paymentID).Return(paymentIn(domain.StateFailed), nil)
			},
			wantErr: domain.ErrNotRefundable,
		},
		{
			name: "an unknown payment",
			mock: func(f *fixture) {
				f.payments.EXPECT().ByID(gomock.Any(), paymentID).Return(nil, domain.ErrPaymentNotFound)
			},
			wantErr: domain.ErrPaymentNotFound,
		},
		{
			name: "an announcement that cannot be stored",
			mock: func(f *fixture) {
				f.expectProviderRefund(f.expectOpenRefund(refundIn(domain.RefundPending)), nil)
				f.expectUpdateRefund(refundIn(domain.RefundPending))
				f.events.EXPECT().RefundSucceeded(gomock.Any(), announced).Return(errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.RefundPayment(t.Context(), refundInput)

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("RefundPayment = %t, %v, want %t, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

// FailRefund gives a refund up and announces it, also one no try got as far as storing. A refund that is settled does
// not change, and one that asks for what cannot go back is logged for the operator.
func TestFailRefund(t *testing.T) {
	announced := contract.RefundFailed{
		EventID:   "id-2",
		RefundID:  refundID,
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Amount:    2250,
		Currency:  "USD",
		Reason:    contract.FailureProviderUnavailable,
	}
	from := func(state domain.RefundState) func(f *fixture) {
		return func(f *fixture) {
			f.expectOpenRefund(refundIn(state))
			f.expectUpdateRefund(refundIn(state))
		}
	}
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    bool
		wantErr error
		wantLog string // "" means none
	}{
		{
			name: "a pending refund",
			mock: func(f *fixture) {
				from(domain.RefundPending)(f)
				f.events.EXPECT().RefundFailed(gomock.Any(), announced).Return(nil)
			},
			want: true,
		},
		{name: "a refund made before", mock: from(domain.RefundSucceeded)},
		{name: "a refund given up before", mock: from(domain.RefundFailed)},
		{
			name: "a payment that was not paid",
			mock: func(f *fixture) {
				f.payments.EXPECT().ByID(gomock.Any(), paymentID).Return(paymentIn(domain.StateProcessing), nil)
			},
			wantLog: `"payment_id":"payment-1","cause":"the payment cannot be refunded"`,
		},
		{
			name: "an unknown payment",
			mock: func(f *fixture) {
				f.payments.EXPECT().ByID(gomock.Any(), paymentID).Return(nil, domain.ErrPaymentNotFound)
			},
			wantLog: `"level":"WARN"`,
		},
		{
			name: "a store failure",
			mock: func(f *fixture) {
				f.payments.EXPECT().ByID(gomock.Any(), paymentID).Return(nil, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.FailRefund(t.Context(), refundInput, contract.FailureProviderUnavailable)

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("FailRefund = %t, %v, want %t, %v", got, err, tc.want, tc.wantErr)
			}
			logs := f.logs.String()
			if tc.wantLog == "" && logs != "" || !strings.Contains(logs, tc.wantLog) {
				t.Errorf("logs = %s, want a record with %q", logs, tc.wantLog)
			}
		})
	}
}
