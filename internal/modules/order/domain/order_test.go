package domain_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

// draftFixture is an order of two mugs and a teapot, 5000 in all, with 500 off, expiring 15 minutes after baseTime.
func draftFixture() domain.Draft {
	return domain.Draft{
		ID:        "order-1",
		AccountID: "account-1",
		Lines: []domain.Line{
			{ProductID: "mug", Name: "Mug", Quantity: 2, UnitPrice: 1250},
			{ProductID: "teapot", Name: "Teapot", Quantity: 1, UnitPrice: 2500},
		},
		Currency:    "USD",
		VoucherCode: "WELCOME10",
		Discount:    500,
		Address:     domain.Address{Recipient: "Ada Lovelace", City: "London"},
		ExpiresAt:   baseTime.Add(15 * time.Minute),
	}
}

// orderIn is the order of draftFixture in state.
func orderIn(state domain.State) *domain.Order {
	return domain.RestoreOrder(domain.OrderStored{
		ID:        "order-1",
		AccountID: "account-1",
		State:     state,
		ExpiresAt: baseTime.Add(15 * time.Minute),
		History:   []domain.HistoryEntry{{State: domain.StatePending, At: baseTime}},
	})
}

// A new order is pending, with the totals of its lines and its discount and the first entry of its history.
func TestNewOrder(t *testing.T) {
	draft := draftFixture()

	order, err := domain.NewOrder(draft, baseTime)
	if err != nil {
		t.Fatalf("NewOrder = %v, want nil", err)
	}

	want := domain.OrderStored{
		ID:          "order-1",
		AccountID:   "account-1",
		State:       domain.StatePending,
		Lines:       draft.Lines,
		Currency:    "USD",
		Subtotal:    5000,
		VoucherCode: "WELCOME10",
		Discount:    500,
		Total:       4500,
		Address:     draft.Address,
		PlacedAt:    baseTime,
		ExpiresAt:   draft.ExpiresAt,
		History:     []domain.HistoryEntry{{State: domain.StatePending, At: baseTime}},
	}
	if got := order.Stored(); !reflect.DeepEqual(got, want) {
		t.Errorf("Stored = %+v, want %+v", got, want)
	}
}

// NewOrder takes a discount up to the whole subtotal, and refuses a draft that is no order.
func TestNewOrderRules(t *testing.T) {
	tCases := []struct {
		name   string
		change func(draft *domain.Draft)
		want   error
	}{
		{name: "a discount of the whole subtotal", change: func(draft *domain.Draft) { draft.Discount = 5000 }},
		{
			name:   "a discount above the subtotal",
			change: func(draft *domain.Draft) { draft.Discount = 5001 },
			want:   domain.ErrInvalidOrder,
		},
		{
			name:   "a negative discount",
			change: func(draft *domain.Draft) { draft.Discount = -1 },
			want:   domain.ErrInvalidOrder,
		},
		{
			name:   "no lines",
			change: func(draft *domain.Draft) { draft.Lines, draft.Discount = nil, 0 },
			want:   domain.ErrInvalidOrder,
		},
		{
			name:   "a line of no units",
			change: func(draft *domain.Draft) { draft.Lines[1].Quantity = 0 },
			want:   domain.ErrInvalidOrder,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			draft := draftFixture()
			tc.change(&draft)

			if _, err := domain.NewOrder(draft, baseTime); !errors.Is(err, tc.want) {
				t.Errorf("NewOrder = %v, want %v", err, tc.want)
			}
		})
	}
}

// states are those of an order.
var states = []domain.State{
	domain.StatePending,
	domain.StatePaid,
	domain.StateShipped,
	domain.StateDelivered,
	domain.StateCancelled,
	domain.StateRefundPending,
	domain.StateRefunded,
}

// A pending order is cancelled, and a paid one awaits its refund; its history then says when and why. In any other
// state an order cannot be cancelled, and stays as it was.
func TestOrderCancel(t *testing.T) {
	cancelledAt := baseTime.Add(time.Minute)
	becomes := map[domain.State]domain.State{
		domain.StatePending: domain.StateCancelled,
		domain.StatePaid:    domain.StateRefundPending,
	}
	for _, state := range states {
		order, wantErr := orderIn(state), domain.ErrInvalidTransition
		want := order.Stored()
		if next, ok := becomes[state]; ok {
			want.State, wantErr = next, nil
			want.History = append(want.History, domain.HistoryEntry{State: next, Note: "customer", At: cancelledAt})
		}

		err := order.Cancel("customer", cancelledAt)

		if !errors.Is(err, wantErr) || !reflect.DeepEqual(order.Stored(), want) {
			t.Errorf("%s order: Cancel = %v, %+v, want %v, %+v", state, err, order.Stored(), wantErr, want)
		}
	}
}

// Expire cancels a pending order from its expiry on. PayableAt is the other side of the same line: an order can be paid
// until just before it.
func TestOrderExpire(t *testing.T) {
	expiresAt := baseTime.Add(15 * time.Minute)
	tCases := []struct {
		name        string
		state       domain.State
		now         time.Time
		wantPayable bool
		wantExpired bool
	}{
		{name: "before its expiry", state: domain.StatePending, now: expiresAt.Add(-time.Second), wantPayable: true},
		{name: "at its expiry", state: domain.StatePending, now: expiresAt, wantExpired: true},
		{name: "a paid order", state: domain.StatePaid, now: expiresAt.Add(time.Hour)},
		{name: "an order cancelled before", state: domain.StateCancelled, now: expiresAt.Add(time.Hour)},
		{name: "a cancelled order in its time", state: domain.StateCancelled, now: baseTime},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			order := orderIn(tc.state)

			payable, expired := order.PayableAt(tc.now), order.Expire("expired", tc.now)

			if payable != tc.wantPayable || expired != tc.wantExpired {
				t.Errorf("payable %t, expired %t, want %t, %t", payable, expired, tc.wantPayable, tc.wantExpired)
			}
			if tc.wantExpired && order.Stored().State != domain.StateCancelled {
				t.Errorf("state = %s, want cancelled", order.Stored().State)
			}
		})
	}
}

// A payment pays a pending order, whether or not its time is over. On a cancelled one it is only recorded, and one paid
// before keeps the payment it has.
func TestOrderPay(t *testing.T) {
	paidAt := baseTime.Add(time.Hour)
	tCases := []struct {
		name        string
		state       domain.State
		want        bool
		wantState   domain.State
		wantPayment string
		wantHistory []domain.HistoryEntry
	}{
		{
			name:        "a pending order",
			state:       domain.StatePending,
			want:        true,
			wantState:   domain.StatePaid,
			wantPayment: "payment-1",
			wantHistory: []domain.HistoryEntry{{State: domain.StatePaid, At: paidAt}},
		},
		{
			name:        "a cancelled order",
			state:       domain.StateCancelled,
			wantState:   domain.StateCancelled,
			wantPayment: "payment-1",
			wantHistory: []domain.HistoryEntry{
				{State: domain.StateCancelled, Note: "paid after it was cancelled", At: paidAt},
			},
		},
		{name: "a paid order", state: domain.StatePaid, wantState: domain.StatePaid},
		{name: "a shipped order", state: domain.StateShipped, wantState: domain.StateShipped},
		{name: "a delivered order", state: domain.StateDelivered, wantState: domain.StateDelivered},
		{name: "one awaiting its refund", state: domain.StateRefundPending, wantState: domain.StateRefundPending},
		{name: "a refunded order", state: domain.StateRefunded, wantState: domain.StateRefunded},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			order := orderIn(tc.state)

			got := order.Pay("payment-1", paidAt)

			stored := order.Stored()
			if got != tc.want || stored.State != tc.wantState || stored.PaymentID != tc.wantPayment {
				t.Errorf("Pay = %t, %s by %q, want %t, %s by %q",
					got, stored.State, stored.PaymentID, tc.want, tc.wantState, tc.wantPayment)
			}
			if added := stored.History[1:]; !slices.Equal(added, tc.wantHistory) {
				t.Errorf("history = %+v, want %+v added", added, tc.wantHistory)
			}
		})
	}
}

// Only a paid order can be shipped, with a tracking of 1 to 100 characters, which loses the spaces around it. A refused
// shipment leaves the order as it was.
func TestOrderShip(t *testing.T) {
	longest := strings.Repeat("é", 100)
	tCases := []struct {
		name         string
		state        domain.State
		tracking     string
		want         error
		wantTracking string
	}{
		{name: "a paid order", state: domain.StatePaid, tracking: " JNE 0042\n", wantTracking: "JNE 0042"},
		{name: "the longest tracking", state: domain.StatePaid, tracking: longest, wantTracking: longest},
		{name: "a tracking too long", state: domain.StatePaid, tracking: longest + "é", want: domain.ErrInvalidTracking},
		{name: "no tracking", state: domain.StatePaid, want: domain.ErrInvalidTracking},
		{name: "a blank tracking", state: domain.StatePaid, tracking: "  ", want: domain.ErrInvalidTracking},
		{name: "a pending order", state: domain.StatePending, tracking: "JNE", want: domain.ErrInvalidTransition},
		{name: "a shipped order", state: domain.StateShipped, tracking: "JNE", want: domain.ErrInvalidTransition},
		{name: "a delivered order", state: domain.StateDelivered, tracking: "JNE", want: domain.ErrInvalidTransition},
		{name: "a cancelled order", state: domain.StateCancelled, tracking: "JNE", want: domain.ErrInvalidTransition},
		{
			name:     "one awaiting its refund",
			state:    domain.StateRefundPending,
			tracking: "JNE",
			want:     domain.ErrInvalidTransition,
		},
		{name: "a refunded order", state: domain.StateRefunded, tracking: "JNE", want: domain.ErrInvalidTransition},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			order, shippedAt := orderIn(tc.state), baseTime.Add(time.Hour)
			want := order.Stored()
			if tc.want == nil {
				want.State, want.Tracking = domain.StateShipped, tc.wantTracking
				want.History = append(want.History, domain.HistoryEntry{State: domain.StateShipped, At: shippedAt})
			}

			err := order.Ship(tc.tracking, shippedAt)

			if !errors.Is(err, tc.want) || !reflect.DeepEqual(order.Stored(), want) {
				t.Errorf("Ship = %v, %+v, want %v, %+v", err, order.Stored(), tc.want, want)
			}
		})
	}
}

// Only a shipped order can be delivered. A refused delivery leaves the order as it was.
func TestOrderDeliver(t *testing.T) {
	deliveredAt := baseTime.Add(2 * time.Hour)
	for _, state := range states {
		order, wantErr := orderIn(state), domain.ErrInvalidTransition
		want := order.Stored()
		if state == domain.StateShipped {
			want.State, wantErr = domain.StateDelivered, nil
			want.History = append(want.History, domain.HistoryEntry{State: domain.StateDelivered, At: deliveredAt})
		}

		err := order.Deliver(deliveredAt)

		if !errors.Is(err, wantErr) || !reflect.DeepEqual(order.Stored(), want) {
			t.Errorf("%s order: Deliver = %v, %+v, want %v, %+v", state, err, order.Stored(), wantErr, want)
		}
	}
}

// Valid knows the states of an order and nothing else.
func TestStateValid(t *testing.T) {
	for _, state := range states {
		if !state.Valid() {
			t.Errorf("%q: Valid = false, want true", state)
		}
	}
	for _, state := range []domain.State{"lost", ""} {
		if state.Valid() {
			t.Errorf("%q: Valid = true, want false", state)
		}
	}
}

// A payment that failed is recorded with its reason and changes nothing else.
func TestOrderRecordPaymentFailure(t *testing.T) {
	order, failedAt := orderIn(domain.StatePending), baseTime.Add(time.Minute)

	order.RecordPaymentFailure("card_declined", failedAt)

	stored := order.Stored()
	want := domain.HistoryEntry{State: domain.StatePending, Note: "payment failed: card_declined", At: failedAt}
	if stored.State != domain.StatePending || stored.PaymentID != "" || stored.History[1] != want {
		t.Errorf("order = %+v, want it pending with %+v last", stored, want)
	}
}

// A refund makes an order that awaits it refunded, and is noted on a cancelled one. An order in any other state stays
// as it was.
func TestOrderRecordRefund(t *testing.T) {
	refundedAt := baseTime.Add(time.Hour)
	recorded := map[domain.State]domain.HistoryEntry{
		domain.StateRefundPending: {State: domain.StateRefunded, At: refundedAt},
		domain.StateCancelled:     {State: domain.StateCancelled, Note: "payment refunded", At: refundedAt},
	}
	for _, state := range states {
		order := orderIn(state)
		want := order.Stored()
		if entry, ok := recorded[state]; ok {
			want.State, want.History = entry.State, append(want.History, entry)
		}

		got := order.RecordRefund(refundedAt)

		if got != (state == domain.StateRefundPending) || !reflect.DeepEqual(order.Stored(), want) {
			t.Errorf("%s order: RecordRefund = %t, %+v, want %+v", state, got, order.Stored(), want)
		}
	}
}

// Stored hands out a copy: changing it leaves the order as it was.
func TestOrderStoredIsACopy(t *testing.T) {
	order, err := domain.NewOrder(draftFixture(), baseTime)
	if err != nil {
		t.Fatalf("NewOrder = %v, want nil", err)
	}

	stored := order.Stored()
	stored.Lines[0].Quantity, stored.History[0].Note = 99, "changed"

	if again := order.Stored(); again.Lines[0].Quantity != 2 || again.History[0].Note != "" {
		t.Errorf("Stored = %+v, want the order unchanged", again)
	}
}

// The errors that name products say which.
func TestProductErrors(t *testing.T) {
	unavailable := &domain.ProductUnavailableError{ProductIDs: []string{"mug", "teapot"}}
	if got, want := unavailable.Error(), "no longer sold: mug, teapot"; got != want {
		t.Errorf("Error = %q, want %q", got, want)
	}
	short := &domain.OutOfStockError{ProductIDs: []string{"mug"}}
	if got, want := short.Error(), "out of stock: mug"; got != want {
		t.Errorf("Error = %q, want %q", got, want)
	}
}
