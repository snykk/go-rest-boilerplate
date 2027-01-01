package domain

import "time"

// HoldState is where a hold stands.
type HoldState string

// The states of a hold. A held one may still lose its order, because the checkout that made it died; an ordered one
// belongs to an order that can still be paid. A redeemed one is used up, until its order is refunded. Released and
// returned are final, except that a payment redeems a released one.
const (
	StateHeld     HoldState = "held"
	StateOrdered  HoldState = "ordered"
	StateRedeemed HoldState = "redeemed"
	StateReleased HoldState = "released"
	StateReturned HoldState = "returned"
)

// Hold is one use of a voucher that an order holds, with the discount it gives. Its state changes only through its
// methods.
type Hold struct {
	stored HoldStored
}

// HoldStored is the state of a hold as a store keeps it.
type HoldStored struct {
	OrderID   string
	VoucherID string
	// Code is the voucher's code.
	Code      string
	AccountID string
	// Discount is what the voucher takes off the order, in the minor unit of the store's currency.
	Discount  int64
	State     HoldState
	ExpiresAt time.Time
}

// HoldRequest names the order that asks to hold a voucher.
type HoldRequest struct {
	OrderID   string
	AccountID string
	Subtotal  int64
	ExpiresAt time.Time
}

// Hold returns a hold of one use of the voucher for the order of request, whose account has used the voucher
// accountUses times, with the discount Quote gives at now. It returns the errors of Quote.
func (v *Voucher) Hold(request HoldRequest, accountUses int, now time.Time) (*Hold, error) {
	discount, err := v.Quote(accountUses, request.Subtotal, now)
	if err != nil {
		return nil, err
	}
	return &Hold{stored: HoldStored{
		OrderID:   request.OrderID,
		VoucherID: v.id,
		Code:      v.terms.Code,
		AccountID: request.AccountID,
		Discount:  discount,
		State:     StateHeld,
		ExpiresAt: request.ExpiresAt,
	}}, nil
}

// RestoreHold returns the hold a store kept as stored. It is for gateways that load stored holds, not a way to create
// one: it does not check the rules again.
func RestoreHold(stored HoldStored) *Hold {
	return &Hold{stored: stored}
}

// Stored returns the hold's state as a store keeps it, for a gateway that saves the hold.
func (h *Hold) Stored() HoldStored { return h.stored }

// State returns where the hold stands.
func (h *Hold) State() HoldState { return h.stored.State }

// Code returns the voucher's code.
func (h *Hold) Code() string { return h.stored.Code }

// Discount returns what the voucher takes off the order.
func (h *Hold) Discount() int64 { return h.stored.Discount }

// MarkOrdered records that the order was placed: a held use no longer expires. Any other stays as it is.
func (h *Hold) MarkOrdered() {
	if h.stored.State == StateHeld {
		h.stored.State = StateOrdered
	}
}

// Redeem records that the order was paid. It also redeems a held use, since a payment implies the order, and a released
// one, which may have been given to another order. A redeemed and a returned one stay as they are.
func (h *Hold) Redeem() {
	if h.stored.State != StateReturned {
		h.stored.State = StateRedeemed
	}
}

// Return gives a redeemed use back because the paid order was refunded. A returned one stays as it is. It returns
// ErrNotRedeemed in any other state, where the payment that the refund implies was not seen yet.
func (h *Hold) Return() error {
	if h.stored.State != StateRedeemed && h.stored.State != StateReturned {
		return ErrNotRedeemed
	}
	h.stored.State = StateReturned
	return nil
}

// Cancel gives the use back because the order was cancelled. One whose order was paid stays as it is, and so does a
// released one.
func (h *Hold) Cancel() {
	if h.stored.State == StateHeld || h.stored.State == StateOrdered {
		h.stored.State = StateReleased
	}
}

// Release gives back the use of an order that was never placed. One in any other state than held stays as it is.
func (h *Hold) Release() {
	if h.stored.State == StateHeld {
		h.stored.State = StateReleased
	}
}

// Expire releases a held use whose expiry is not after now, and reports whether it did.
func (h *Hold) Expire(now time.Time) bool {
	if h.stored.State != StateHeld || h.stored.ExpiresAt.After(now) {
		return false
	}
	h.stored.State = StateReleased
	return true
}

// UseChangeBetween returns what moving a hold from one state to another adds to the uses of its voucher. A hold that
// does not exist yet is in the state "".
func UseChangeBetween(from, to HoldState) Use {
	before, after := useOf(from), useOf(to)
	return Use{Held: after.Held - before.Held, Redeemed: after.Redeemed - before.Redeemed}
}

func useOf(state HoldState) Use {
	switch state {
	case StateHeld, StateOrdered:
		return Use{Held: 1}
	case StateRedeemed:
		return Use{Redeemed: 1}
	default:
		return Use{}
	}
}
