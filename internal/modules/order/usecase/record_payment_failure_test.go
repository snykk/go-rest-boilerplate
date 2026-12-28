package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// RecordPaymentFailure notes a failed payment on its order once, and leaves the order as it is.
func TestRecordPaymentFailure(t *testing.T) {
	f, order := newFixture(t), orderIn(domain.StatePending, baseTime.Add(window))
	f.expectSeen(false, nil)
	f.expectUpdate(order)
	f.expectSeen(true, nil)

	for range 2 {
		if err := f.useCase.RecordPaymentFailure(t.Context(), paymentEvent, "card_declined"); err != nil {
			t.Fatalf("RecordPaymentFailure = %v, want nil", err)
		}
	}

	stored := order.Stored()
	want := domain.HistoryEntry{State: domain.StatePending, Note: "payment failed: card_declined", At: baseTime}
	if stored.State != domain.StatePending || len(stored.History) != 2 || stored.History[1] != want {
		t.Errorf("order = %+v, want it pending with %+v last", stored, want)
	}
}

// The failure of a payment that cannot be recorded is returned, so the event comes again.
func TestRecordPaymentFailureErrors(t *testing.T) {
	tCases := []struct {
		name string
		mock func(f *fixture)
		want error
	}{
		{name: "an inbox that fails", mock: func(f *fixture) { f.expectSeen(false, errStoreDown) }, want: errStoreDown},
		{
			name: "an unknown order",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.orders.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(nil, domain.ErrOrderNotFound)
			},
			want: domain.ErrOrderNotFound,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			err := f.useCase.RecordPaymentFailure(t.Context(), paymentEvent, "card_declined")

			if !errors.Is(err, tc.want) {
				t.Errorf("RecordPaymentFailure = %v, want %v", err, tc.want)
			}
		})
	}
}
