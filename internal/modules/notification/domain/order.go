package domain

// PaidOrder is what a customer is told of an order they paid. Amounts are in the minor unit of Currency.
type PaidOrder struct {
	ID       string
	Lines    []Line
	Subtotal int64
	Discount int64
	Total    int64
	Currency string
}

// Line is a product of an order, at the price it was ordered at.
type Line struct {
	Product   string
	Quantity  int
	UnitPrice int64
}

// Total returns the price of the line's units.
func (l Line) Total() int64 { return l.UnitPrice * int64(l.Quantity) }

// CancelledOrder is what a customer is told of an order that was cancelled.
type CancelledOrder struct {
	ID     string
	Reason Reason
}

// Reason is why an order was cancelled.
type Reason int

// The reasons an order is cancelled for.
const (
	// ReasonUnknown is a reason the module has no words for.
	ReasonUnknown Reason = iota
	// ReasonNotPaid is that of an order nobody paid in time.
	ReasonNotPaid
	// ReasonCustomer is that of an order its customer cancelled, and ReasonStaff that of one staff did.
	ReasonCustomer
	ReasonStaff
)
