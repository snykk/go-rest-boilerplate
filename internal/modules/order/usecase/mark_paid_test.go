package usecase_test

import (
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// paymentEvent is an event about the payment of the account's order.
var paymentEvent = usecase.PaymentEvent{ID: "payment-event-1", OrderID: orderID, PaymentID: "payment-1", Amount: 5000}

// expectSeen makes the inbox say whether it had paymentEvent.
func (f *fixture) expectSeen(seen bool, err error) {
	f.inbox.EXPECT().Seen(gomock.Any(), paymentEvent.ID).Return(seen, err)
}

// MarkPaid pays a pending order once, also past its expiry, and announces it. The payment of a cancelled order is
// recorded, and its refund requested.
func TestMarkPaid(t *testing.T) {
	expectPaid := func(f *fixture, err error) {
		f.events.EXPECT().Paid(gomock.Any(), contract.OrderPaid{
			EventID:   "id-1",
			OrderID:   orderID,
			AccountID: accountID,
			At:        baseTime,
			PaymentID: "payment-1",
			Lines: []contract.Line{
				{ProductID: "mug", Quantity: 2, UnitPrice: 1250},
				{ProductID: "teapot", Quantity: 1, UnitPrice: 2500},
			},
			Subtotal: 5000,
			Total:    5000,
			Currency: "USD",
		}).Return(err)
	}
	expectRefund := func(f *fixture, err error) {
		f.events.EXPECT().RefundRequested(gomock.Any(), contract.OrderRefundRequested{
			EventID:   "id-1",
			OrderID:   orderID,
			PaymentID: "payment-1",
			At:        baseTime,
			Amount:    5000,
			Currency:  "USD",
			Reason:    "order_cancelled",
		}).Return(err)
	}
	tCases := []struct {
		name      string
		mock      func(f *fixture)
		wantPaid  bool
		wantState domain.State // "" means no order
		wantErr   error
		wantLog   string // part of the record; "" means none
	}{
		{
			name: "a pending order",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StatePending, baseTime.Add(window)))
				expectPaid(f, nil)
			},
			wantPaid:  true,
			wantState: domain.StatePaid,
		},
		{
			name: "a pending order whose time is over",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StatePending, baseTime.Add(-window)))
				expectPaid(f, nil)
			},
			wantPaid:  true,
			wantState: domain.StatePaid,
		},
		{
			name: "a cancelled order",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StateCancelled, baseTime))
				expectRefund(f, nil)
			},
			wantState: domain.StateCancelled,
			wantLog:   `"level":"INFO","msg":"late payment to be refunded"`,
		},
		{
			name: "a cancelled order whose refund cannot be requested",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StateCancelled, baseTime))
				expectRefund(f, errStoreDown)
			},
			wantErr: errStoreDown,
		},
		{
			name: "an order paid before",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StatePaid, baseTime))
			},
			wantState: domain.StatePaid,
		},
		{name: "an event handled before", mock: func(f *fixture) { f.expectSeen(true, nil) }},
		{name: "an inbox that fails", mock: func(f *fixture) { f.expectSeen(false, errStoreDown) }, wantErr: errStoreDown},
		{
			name: "an unknown order",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.orders.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).Return(nil, domain.ErrOrderNotFound)
			},
			wantErr: domain.ErrOrderNotFound,
		},
		{
			name: "an announcement that cannot be stored",
			mock: func(f *fixture) {
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StatePending, baseTime.Add(window)))
				expectPaid(f, errStoreDown)
			},
			wantErr: errStoreDown,
		},
		{
			name: "a change that cannot be committed",
			mock: func(f *fixture) {
				f.unit.fail = errStoreDown
				f.expectSeen(false, nil)
				f.expectUpdate(orderIn(domain.StatePending, baseTime.Add(window)))
				expectPaid(f, nil)
			},
			wantErr: errStoreDown,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			got, paid, err := f.useCase.MarkPaid(t.Context(), paymentEvent)

			if !errors.Is(err, tc.wantErr) || paid != tc.wantPaid || got.State != tc.wantState {
				t.Errorf("MarkPaid = %+v, %t, %v, want state %q, %t, %v", got, paid, err, tc.wantState, tc.wantPaid, tc.wantErr)
			}
			logs := f.logs.String()
			if tc.wantLog == "" && logs != "" || !strings.Contains(logs, tc.wantLog) {
				t.Errorf("logs = %s, want a record with %q", logs, tc.wantLog)
			}
		})
	}
}
