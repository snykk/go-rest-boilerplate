package domain_test

import (
	"errors"
	"reflect"
	"slices"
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

// Only a pending order can be cancelled; its history then says when and why.
func TestOrderCancel(t *testing.T) {
	cancelledAt := baseTime.Add(time.Minute)
	tCases := []struct {
		name        string
		state       domain.State
		want        error
		wantState   domain.State
		wantHistory int
	}{
		{name: "a pending order", state: domain.StatePending, wantState: domain.StateCancelled, wantHistory: 2},
		{
			name:        "a paid order",
			state:       domain.StatePaid,
			want:        domain.ErrInvalidTransition,
			wantState:   domain.StatePaid,
			wantHistory: 1,
		},
		{
			name:        "a cancelled order",
			state:       domain.StateCancelled,
			want:        domain.ErrInvalidTransition,
			wantState:   domain.StateCancelled,
			wantHistory: 1,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			order := orderIn(tc.state)

			err := order.Cancel("customer", cancelledAt)

			if !errors.Is(err, tc.want) {
				t.Fatalf("Cancel = %v, want %v", err, tc.want)
			}
			stored := order.Stored()
			if stored.State != tc.wantState || len(stored.History) != tc.wantHistory {
				t.Fatalf("order = %+v, want %s with %d history entries", stored, tc.wantState, tc.wantHistory)
			}
			entry := domain.HistoryEntry{State: domain.StateCancelled, Note: "customer", At: cancelledAt}
			if tc.want == nil && stored.History[1] != entry {
				t.Errorf("history = %+v, want %+v last", stored.History, entry)
			}
		})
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

// A payment pays a pending order, whether or not its time is over. On a cancelled one it is only recorded, and a paid
// one keeps the payment it has.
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

// A refund is recorded on a cancelled order alone.
func TestOrderRecordRefund(t *testing.T) {
	refundedAt := baseTime.Add(time.Hour)
	for _, state := range []domain.State{domain.StatePending, domain.StatePaid, domain.StateCancelled} {
		order := orderIn(state)
		want := order.Stored()
		if state == domain.StateCancelled {
			entry := domain.HistoryEntry{State: domain.StateCancelled, Note: "payment refunded", At: refundedAt}
			want.History = append(want.History, entry)
		}

		got := order.RecordRefund(refundedAt)

		if got != (state == domain.StateCancelled) || !reflect.DeepEqual(order.Stored(), want) {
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
