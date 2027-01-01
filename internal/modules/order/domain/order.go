// Package domain holds the orders of the store's customers and the rules they keep, whatever stores or serves them.
package domain

import (
	"slices"
	"time"
)

// State is where an order stands.
type State string

// The states of an order. A pending one awaits its payment until it expires; a paid and a cancelled one are final.
const (
	StatePending   State = "pending"
	StatePaid      State = "paid"
	StateCancelled State = "cancelled"
)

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
	PlacedAt  time.Time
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

// Cancel cancels a pending order at now for reason. It returns ErrInvalidTransition in any other state.
func (o *Order) Cancel(reason string, now time.Time) error {
	if o.stored.State != StatePending {
		return ErrInvalidTransition
	}
	o.moveTo(StateCancelled, reason, now)
	return nil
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
// payment, for the money to be given back. A paid one does not change.
func (o *Order) Pay(paymentID string, now time.Time) bool {
	if o.stored.State == StatePaid {
		return false
	}
	o.stored.PaymentID = paymentID
	if o.stored.State == StateCancelled {
		o.moveTo(StateCancelled, notePaidLate, now)
		return false
	}
	o.moveTo(StatePaid, "", now)
	return true
}

// RecordPaymentFailure records at now that a payment of the order failed for reason. The order stays in its state, so a
// pending one can be paid again.
func (o *Order) RecordPaymentFailure(reason string, now time.Time) {
	o.moveTo(o.stored.State, "payment failed: "+reason, now)
}

// RecordRefund records at now that the money of a cancelled order's payment went back, and reports whether it did. An
// order in any other state does not change.
func (o *Order) RecordRefund(now time.Time) bool {
	if o.stored.State != StateCancelled {
		return false
	}
	o.moveTo(StateCancelled, noteRefunded, now)
	return true
}

func (o *Order) moveTo(state State, note string, now time.Time) {
	o.stored.State = state
	o.stored.History = append(o.stored.History, HistoryEntry{State: state, Note: note, At: now})
}
