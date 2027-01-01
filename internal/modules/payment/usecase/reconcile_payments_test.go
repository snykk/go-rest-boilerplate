package usecase_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// expectUnsettled makes the store have payments to ask the provider about, given by their IDs.
func (f *fixture) expectUnsettled(paymentIDs ...string) {
	f.payments.EXPECT().Unsettled(gomock.Any(), baseTime, 50).Return(paymentIDs, nil)
}

// expectQuestion makes the store put off the payment id, whose intent has the same ID, and then the provider answer
// for it.
func (f *fixture) expectQuestion(id string, outcome usecase.IntentOutcome, err error) *domain.Payment {
	stored := paymentIn(domain.StateProcessing).Stored()
	stored.ID, stored.IntentID = id, id
	payment := domain.RestorePayment(stored)
	put := f.payments.EXPECT().Update(gomock.Any(), id, gomock.Any()).DoAndReturn(change(payment))
	f.provider.EXPECT().Intent(gomock.Any(), id).Return(outcome, err).After(put)
	return payment
}

// expectSettled makes the store take a settlement of payment, as it does for a webhook.
func (f *fixture) expectSettled(payment *domain.Payment) {
	id := payment.Stored().ID
	f.payments.EXPECT().ByIntent(gomock.Any(), id).Return(payment, nil)
	f.payments.EXPECT().Update(gomock.Any(), id, gomock.Any()).DoAndReturn(change(payment))
}

// ReconcilePayments asks the provider about each payment that is due, once it has put the next question off, and
// settles those it has an answer for. What goes wrong with one payment does not keep the others from being asked about.
func TestReconcilePayments(t *testing.T) {
	paid := usecase.IntentOutcome{Settled: true, Paid: true}
	declined := usecase.IntentOutcome{Settled: true, FailureReason: "card_declined"}
	tCases := []struct {
		name    string
		mock    func(f *fixture)
		want    usecase.Reconciled
		wantErr error
		wantLog string // in the one record; "" means none
	}{
		{
			name: "a paid, a declined and an unconfirmed payment",
			mock: func(f *fixture) {
				f.expectUnsettled("a", "b", "c")
				f.expectSettled(f.expectQuestion("a", paid, nil))
				f.events.EXPECT().Succeeded(gomock.Any(), gomock.Any()).Return(nil)
				f.expectSettled(f.expectQuestion("b", declined, nil))
				f.events.EXPECT().Failed(gomock.Any(), gomock.Any()).Return(nil)
				f.expectQuestion("c", usecase.IntentOutcome{}, nil)
			},
			want: usecase.Reconciled{Succeeded: 1, Failed: 1},
		},
		{name: "nothing is due", mock: func(f *fixture) { f.expectUnsettled() }},
		{
			name: "the provider cannot answer for one payment",
			mock: func(f *fixture) {
				f.expectUnsettled("a", "b")
				f.expectQuestion("a", usecase.IntentOutcome{}, domain.ErrProviderUnavailable)
				f.expectSettled(f.expectQuestion("b", paid, nil))
				f.events.EXPECT().Succeeded(gomock.Any(), gomock.Any()).Return(nil)
			},
			want:    usecase.Reconciled{Succeeded: 1},
			wantErr: domain.ErrProviderUnavailable,
		},
		{
			name: "the provider does not know a payment",
			mock: func(f *fixture) {
				f.expectUnsettled("a")
				f.expectQuestion("a", usecase.IntentOutcome{}, domain.ErrIntentNotFound)
			},
			wantLog: `"level":"WARN","msg":"provider does not know the payment","payment_id":"a","intent_id":"a"`,
		},
		{
			name: "a webhook settles a payment before the question",
			mock: func(f *fixture) {
				f.expectUnsettled(paymentID)
				f.expectUpdate(paymentIn(domain.StateSucceeded))
			},
		},
		{
			name: "a webhook settles a payment after the question",
			mock: func(f *fixture) {
				f.expectUnsettled("a")
				stored := f.expectQuestion("a", paid, nil).Stored()
				stored.State = domain.StateSucceeded
				f.expectSettled(domain.RestorePayment(stored))
			},
		},
		{
			name: "the settlement cannot be committed",
			mock: func(f *fixture) {
				f.unit.fail = errStoreDown
				f.expectUnsettled("a")
				f.expectSettled(f.expectQuestion("a", paid, nil))
				f.events.EXPECT().Succeeded(gomock.Any(), gomock.Any()).Return(nil)
			},
			wantErr: errStoreDown,
		},
		{
			name: "the store cannot list the payments",
			mock: func(f *fixture) {
				f.payments.EXPECT().Unsettled(gomock.Any(), baseTime, 50).Return(nil, errStoreDown)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, err := f.useCase.ReconcilePayments(t.Context())

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("ReconcilePayments = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
			logs := f.logs.String()
			if tc.wantLog == "" && logs != "" || !strings.Contains(logs, tc.wantLog) {
				t.Errorf("logs = %s, want a record with %q", logs, tc.wantLog)
			}
		})
	}
}

// The next question about a payment is put off before the provider is asked, by ReconcileAfter for a young one.
func TestReconcilePaymentsPostpones(t *testing.T) {
	f := newFixture(t)
	f.expectUnsettled("a")
	payment := f.expectQuestion("a", usecase.IntentOutcome{}, nil)

	if _, err := f.useCase.ReconcilePayments(t.Context()); err != nil {
		t.Fatalf("ReconcilePayments = %v, want nil", err)
	}

	if got, want := payment.Stored().CheckAt, baseTime.Add(reconcileAfter); got != want {
		t.Errorf("CheckAt = %v, want %v", got, want)
	}
}

// A run whose time is over asks about no further payment.
func TestReconcilePaymentsEnds(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()
	f.payments.EXPECT().Unsettled(gomock.Any(), baseTime, 50).DoAndReturn(
		func(context.Context, time.Time, int) ([]string, error) {
			cancel()
			return []string{"a"}, nil
		})

	got, err := f.useCase.ReconcilePayments(ctx)

	if got != (usecase.Reconciled{}) || !errors.Is(err, context.Canceled) {
		t.Errorf("ReconcilePayments = %+v, %v, want nothing settled and %v", got, err, context.Canceled)
	}
}
