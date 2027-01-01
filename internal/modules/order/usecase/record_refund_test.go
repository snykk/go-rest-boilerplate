package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// RecordRefund notes on a cancelled order that the money went back, once however often the event comes.
func TestRecordRefund(t *testing.T) {
	f, order := newFixture(t), orderIn(domain.StateCancelled, baseTime)
	before := len(order.Stored().History)
	f.expectSeen(false, nil)
	f.expectUpdate(order)
	f.expectSeen(true, nil)

	for range 2 {
		if err := f.useCase.RecordRefund(t.Context(), paymentEvent); err != nil {
			t.Fatalf("RecordRefund = %v, want nil", err)
		}
	}

	history := order.Stored().History
	want := domain.HistoryEntry{State: domain.StateCancelled, Note: "payment refunded", At: baseTime}
	if len(history) != before+1 || history[before] != want {
		t.Errorf("history = %+v, want %+v added", history, want)
	}
}

// A refund that cannot be recorded is an error, so the event comes again.
func TestRecordRefundErrors(t *testing.T) {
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

			err := f.useCase.RecordRefund(t.Context(), paymentEvent)

			if !errors.Is(err, tc.want) {
				t.Errorf("RecordRefund = %v, want %v", err, tc.want)
			}
		})
	}
}
