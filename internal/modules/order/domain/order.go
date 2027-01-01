// Package domain holds the orders of the store's customers and the rules they keep, whatever stores or serves them.
package domain

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// State is where an order stands.
type State string

// The states of an order. A pending one awaits its payment until it expires, a paid one its shipment, and one whose
// refund is pending the money that goes back to its customer. A delivered, a cancelled and a refunded one are final.
const (
	StatePending       State = "pending"
	StatePaid          State = "paid"
	StateShipped       State = "shipped"
	StateDelivered     State = "delivered"
	StateCancelled     State = "cancelled"
	StateRefundPending State = "refund_pending"
	StateRefunded      State = "refunded"
)

// Valid reports whether s is one of the states of an order.
func (s State) Valid() bool {
	switch s {
	case StatePending, StatePaid, StateShipped, StateDelivered, StateCancelled, StateRefundPending, StateRefunded:
		return true
	default:
		return false
	}
}

// maxTracking is the most characters the tracking of a shipment has.
const maxTracking = 100

// notePaidLate is the note of a payment that came after the order was cancelled.
const notePaidLate = "paid after it was cancelled"

// noteRefunded is the note of such a payment whose money went back.
const noteRefunded = "payment refunded"

// Order is what a customer bought, as it was when they checked out: a later change of a product, an address or a
// voucher changes nothing in it. Its state changes only through its methods.
type Order struct {
	stored OrderStored
}

// OrderStored is the state of an order as a store keeps it. Amounts are in the minor unit of Currency.
type OrderStored struct {
	ID        string
	AccountID string
	State     State
	Lines     []Line
	Currency  string
	Subtotal  int64
	// VoucherCode is empty when the order uses no voucher.
	VoucherCode string
	Discount    int64
	Total       int64
	Address     Address
	// PaymentID is the payment that paid the order; empty until then.
	PaymentID string
	// Tracking is how the shipment is followed; empty until the order is shipped.
	Tracking string
	PlacedAt time.Time
	// ExpiresAt is when a pending order is cancelled unless it was paid.
	ExpiresAt time.Time
	// History is what happened to the order, oldest first.
	History []HistoryEntry
}

// Line is a product of an order with its name and price when it was ordered.
type Line struct {
	ProductID string
	Name      string
	Quantity  int
	UnitPrice int64
}

// Total returns the price of the line's units.
func (l Line) Total() int64 { return l.UnitPrice * int64(l.Quantity) }

// Subtotal returns the price of the lines before any discount.
func Subtotal(lines []Line) int64 {
	var subtotal int64
	for _, line := range lines {
		subtotal += line.Total()
	}
	return subtotal
}

// Address is where an order goes. Phone and Note may be empty.
type Address struct {
	Recipient  string
	Phone      string
	Street     string
	City       string
	PostalCode string
	Note       string
}

// HistoryEntry is something that happened to an order: the state it left the order in and a note, such as why it was
// cancelled or why a payment failed, which may be empty.
type HistoryEntry struct {
	State State
	Note  string
	At    time.Time
}

// Draft is what an order is made of.
type Draft struct {
	ID          string
	AccountID   string
	Lines       []Line
	Currency    string
	VoucherCode string
	Discount    int64
	Address     Address
	ExpiresAt   time.Time
}

// NewOrder returns a pending order placed at now. It returns ErrInvalidOrder for a draft without lines, with a line of
// less than one unit, or with a discount that is negative or above the subtotal.
func NewOrder(draft Draft, now time.Time) (*Order, error) {
	subtotal := Subtotal(draft.Lines)
	empty := slices.ContainsFunc(draft.Lines, func(line Line) bool { return line.Quantity < 1 })
	if len(draft.Lines) == 0 || empty || draft.Discount < 0 || draft.Discount > subtotal {
		return nil, ErrInvalidOrder
	}
	return &Order{stored: OrderStored{
		ID:          draft.ID,
		AccountID:   draft.AccountID,
		State:       StatePending,
		Lines:       slices.Clone(draft.Lines),
		Currency:    draft.Currency,
		Subtotal:    subtotal,
		VoucherCode: draft.VoucherCode,
		Discount:    draft.Discount,
		Total:       subtotal - draft.Discount,
		Address:     draft.Address,
		PlacedAt:    now,
		ExpiresAt:   draft.ExpiresAt,
		History:     []HistoryEntry{{State: StatePending, At: now}},
	}}, nil
}

// RestoreOrder returns the order a store kept as stored. It is for gateways that load stored orders, not a way to
// create one: it does not check the rules again.
func RestoreOrder(stored OrderStored) *Order {
	return &Order{stored: stored}
}

// Stored returns the order's state as a store keeps it, for a gateway that saves the order and for the views of it.
func (o *Order) Stored() OrderStored {
	stored := o.stored
	stored.Lines, stored.History = slices.Clone(stored.Lines), slices.Clone(stored.History)
	return stored
}

// OwnedBy reports whether the order is one of the account.
func (o *Order) OwnedBy(accountID string) bool { return o.stored.AccountID == accountID }

// PayableAt reports whether the order can be paid at now: it is pending and has not expired.
func (o *Order) PayableAt(now time.Time) bool {
	return o.stored.State == StatePending && now.Before(o.stored.ExpiresAt)
}

// Cancel cancels at now, for reason, an order that has not left the store. A pending one becomes cancelled. A paid one
// awaits its refund, and keeps what it bought until the money went back. In any other state it returns
// ErrInvalidTransition.
func (o *Order) Cancel(reason string, now time.Time) error {
	switch o.stored.State {
	case StatePending:
		o.moveTo(StateCancelled, reason, now)
		return nil
	case StatePaid:
		o.moveTo(StateRefundPending, reason, now)
		return nil
	default:
		return ErrInvalidTransition
	}
}

// Expire cancels a pending order whose time has run out at now, for reason, and reports whether it did.
func (o *Order) Expire(reason string, now time.Time) bool {
	if o.stored.State != StatePending || now.Before(o.stored.ExpiresAt) {
		return false
	}
	o.moveTo(StateCancelled, reason, now)
	return true
}

// Pay records at now that the payment paid the order, and reports whether it made the order paid. A pending order is
// paid even past its expiry, since it still holds what it sells. A cancelled one stays cancelled and records the
// payment, for the money to be given back. An order paid before does not change.
func (o *Order) Pay(paymentID string, now time.Time) bool {
	switch o.stored.State {
	case StatePending:
		o.stored.PaymentID = paymentID
		o.moveTo(StatePaid, "", now)
		return true
	case StateCancelled:
		o.stored.PaymentID = paymentID
		o.moveTo(StateCancelled, notePaidLate, now)
		return false
	default:
		return false
	}
}

// Ship records at now that a paid order left the store, to be followed by tracking, which loses the spaces around it.
// It returns ErrInvalidTracking for one without 1 to 100 characters, and ErrInvalidTransition in any other state.
func (o *Order) Ship(tracking string, now time.Time) error {
	tracking = strings.TrimSpace(tracking)
	if tracking == "" || utf8.RuneCountInString(tracking) > maxTracking {
		return ErrInvalidTracking
	}
	if o.stored.State != StatePaid {
		return ErrInvalidTransition
	}
	o.stored.Tracking = tracking
	o.moveTo(StateShipped, "", now)
	return nil
}

// Deliver records at now that a shipped order reached its customer. It returns ErrInvalidTransition in any other state.
func (o *Order) Deliver(now time.Time) error {
	if o.stored.State != StateShipped {
		return ErrInvalidTransition
	}
	o.moveTo(StateDelivered, "", now)
	return nil
}

// RecordPaymentFailure records at now that a payment of the order failed for reason. The order stays in its state, so a
// pending one can be paid again.
func (o *Order) RecordPaymentFailure(reason string, now time.Time) {
	o.moveTo(o.stored.State, "payment failed: "+reason, now)
}

// RecordRefund records at now that the money of the order's payment went back, and reports whether it made the order
// refunded. One that awaits its refund becomes refunded. A cancelled one, paid too late, stays cancelled and records
// it. An order in any other state does not change.
func (o *Order) RecordRefund(now time.Time) bool {
	switch o.stored.State {
	case StateRefundPending:
		o.moveTo(StateRefunded, "", now)
		return true
	case StateCancelled:
		o.moveTo(StateCancelled, noteRefunded, now)
		return false
	default:
		return false
	}
}

func (o *Order) moveTo(state State, note string, now time.Time) {
	o.stored.State = state
	o.stored.History = append(o.stored.History, HistoryEntry{State: state, Note: note, At: now})
}
