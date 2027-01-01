package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// RecordRefund makes an order that awaits its refund refunded and announces it with the amount that went back. On a
// cancelled one it only notes it. Either happens once, however often the event comes.
func TestRecordRefund(t *testing.T) {
	tCases := []struct {
		name      string
		state     domain.State
		announced bool
		want      domain.HistoryEntry
	}{
		{
			name:      "an order awaiting its refund",
			state:     domain.StateRefundPending,
			announced: true,
			want:      domain.HistoryEntry{State: domain.StateRefunded, At: baseTime},
		},
		{
			name:  "a cancelled order",
			state: domain.StateCancelled,
			want:  domain.HistoryEntry{State: domain.StateCancelled, Note: "payment refunded", At: baseTime},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f, order := newFixture(t), orderIn(tc.state, baseTime)
			before := len(order.Stored().History)
			f.expectSeen(false, nil)
			f.expectUpdate(order)
			if tc.announced {
				f.events.EXPECT().Refunded(gomock.Any(), contract.OrderRefunded{
					EventID:   "id-1",
					OrderID:   orderID,
					AccountID: accountID,
					PaymentID: paymentEvent.PaymentID,
					At:        baseTime,
					Amount:    paymentEvent.Amount,
					Currency:  "USD",
				}).Return(nil)
			}
			f.expectSeen(true, nil)

			for range 2 {
				if err := f.useCase.RecordRefund(t.Context(), paymentEvent); err != nil {
					t.Fatalf("RecordRefund = %v, want nil", err)
				}
			}

			stored := order.Stored()
			if stored.State != tc.want.State || len(stored.History) != before+1 || stored.History[before] != tc.want {
				t.Errorf("order = %+v, want it %s with %+v added", stored, tc.want.State, tc.want)
			}
		})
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
		{
			name: "the event cannot be stored",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StateRefundPending, baseTime))
				f.events.EXPECT().Refunded(gomock.Any(), gomock.Any()).Return(errStoreDown)
			},
			want: errStoreDown,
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
