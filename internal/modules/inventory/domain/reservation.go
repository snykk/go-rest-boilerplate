package domain

import (
	"cmp"
	"slices"
	"time"
)

// ReservationState is where a reservation stands.
type ReservationState string

// The states of a reservation. A held one may still lose its order, because the checkout that made it died; an
// ordered one belongs to an order that can still be paid. A committed one is sold, until its order is refunded.
// Released and restocked are final, except that a payment commits a released one.
const (
	StateHeld      ReservationState = "held"
	StateOrdered   ReservationState = "ordered"
	StateCommitted ReservationState = "committed"
	StateReleased  ReservationState = "released"
	StateRestocked ReservationState = "restocked"
)

// Item is a quantity of one product.
type Item struct {
	ProductID string
	Quantity  int
}

// Reservation is the stock one order holds, all of it in one state. Its state changes only through its methods.
type Reservation struct {
	orderID   string
	items     []Item
	state     ReservationState
	expiresAt time.Time
}

// ReservationStored is the state of a reservation as a store keeps it.
type ReservationStored struct {
	OrderID   string
	Items     []Item
	State     ReservationState
	ExpiresAt time.Time
}

// NewReservation returns a held reservation of items for the order, in the order of their product IDs, with the
// quantities of one product added up. It returns ErrInvalidReservation when there is no item, or one with a quantity
// under 1.
func NewReservation(orderID string, items []Item, expiresAt time.Time) (*Reservation, error) {
	if len(items) == 0 || slices.ContainsFunc(items, func(item Item) bool { return item.Quantity < 1 }) {
		return nil, ErrInvalidReservation
	}

	sorted := slices.SortedFunc(slices.Values(items), func(a, b Item) int { return cmp.Compare(a.ProductID, b.ProductID) })
	merged := sorted[:1]
	for _, item := range sorted[1:] {
		if last := &merged[len(merged)-1]; last.ProductID == item.ProductID {
			last.Quantity += item.Quantity
			continue
		}
		merged = append(merged, item)
	}
	return &Reservation{orderID: orderID, items: merged, state: StateHeld, expiresAt: expiresAt}, nil
}

// RestoreReservation returns the reservation a store kept as stored. It is for gateways that load stored
// reservations, not a way to create one: it does not check the rules again.
func RestoreReservation(stored ReservationStored) *Reservation {
	return &Reservation{
		orderID:   stored.OrderID,
		items:     slices.Clone(stored.Items),
		state:     stored.State,
		expiresAt: stored.ExpiresAt,
	}
}

// Stored returns the reservation's state as a store keeps it, for a gateway that saves the reservation.
func (r *Reservation) Stored() ReservationStored {
	return ReservationStored{
		OrderID:   r.orderID,
		Items:     slices.Clone(r.items),
		State:     r.state,
		ExpiresAt: r.expiresAt,
	}
}

// State returns where the reservation stands.
func (r *Reservation) State() ReservationState { return r.state }

// MarkOrdered records that the order was placed: a held reservation no longer expires. Any other stays as it is.
func (r *Reservation) MarkOrdered() {
	if r.state == StateHeld {
		r.state = StateOrdered
	}
}

// Commit records that the order was paid: its units leave the store. It also commits a held reservation, since a
// payment implies the order, and a released one, whose units may have been sold to someone else. A committed and a
// restocked one stay as they are.
func (r *Reservation) Commit() {
	if r.state != StateRestocked {
		r.state = StateCommitted
	}
}

// Restock puts the units back in the store because the paid order was refunded. A restocked reservation stays as it is.
// It returns ErrNotCommitted in any other state than committed, where the payment that the refund implies was not seen
// yet.
func (r *Reservation) Restock() error {
	if r.state != StateCommitted && r.state != StateRestocked {
		return ErrNotCommitted
	}
	r.state = StateRestocked
	return nil
}

// Cancel gives the units back because the order was cancelled. One whose order was paid stays as it is, and so does a
// released one.
func (r *Reservation) Cancel() {
	if r.state == StateHeld || r.state == StateOrdered {
		r.state = StateReleased
	}
}

// Release gives back the units of a reservation whose order was never placed. One in any other state than held stays as
// it is.
func (r *Reservation) Release() {
	if r.state == StateHeld {
		r.state = StateReleased
	}
}

// Expire releases a held reservation whose expiry is not after now, and reports whether it did.
func (r *Reservation) Expire(now time.Time) bool {
	if r.state != StateHeld || r.expiresAt.After(now) {
		return false
	}
	r.state = StateReleased
	return true
}

// StockChange is what a change of a reservation's state does to the stock of each of its products, for each unit
// reserved: the units it adds to those on hand and to those reserved.
type StockChange struct {
	OnHand   int
	Reserved int
}

// StockChangeBetween returns what moving a reservation from one state to another does to the stock: the units of a
// held or ordered reservation count as reserved, those of a committed one have left the store, and those of a released
// or restocked one count as neither.
func StockChangeBetween(from, to ReservationState) StockChange {
	before, after := stockOf(from), stockOf(to)
	return StockChange{OnHand: after.OnHand - before.OnHand, Reserved: after.Reserved - before.Reserved}
}

func stockOf(state ReservationState) StockChange {
	switch state {
	case StateHeld, StateOrdered:
		return StockChange{Reserved: 1}
	case StateCommitted:
		return StockChange{OnHand: -1}
	default:
		return StockChange{}
	}
}
