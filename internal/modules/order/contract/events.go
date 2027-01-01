package contract

import "time"

// Stream is the stream that carries the module's events.
const Stream = "events.order"

// The types of the module's events, as the stream names them. The payload of each is the struct of the same name, as
// JSON.
const (
	TypeOrderPlaced          = "order.placed"
	TypeOrderPaid            = "order.paid"
	TypeOrderCancelled       = "order.cancelled"
	TypeOrderRefundRequested = "order.refund_requested"
	TypeOrderRefunded        = "order.refunded"
	TypeOrderShipped         = "order.shipped"
	TypeOrderDelivered       = "order.delivered"
)

// The reasons an order is cancelled for.
const (
	// ReasonExpired is that of an order nobody paid in time.
	ReasonExpired = "expired"
	// ReasonCustomer is that of an order its customer cancelled, and ReasonStaff that of one staff did.
	ReasonCustomer = "customer"
	ReasonStaff    = "staff"
)

// The reasons the money of a payment goes back for.
const (
	// RefundReasonOrderCancelled is that of a payment that came after its order was cancelled.
	RefundReasonOrderCancelled = "order_cancelled"
	// RefundReasonCustomer is that of a paid order its customer cancelled, and RefundReasonStaff that of one staff did.
	RefundReasonCustomer = "customer"
	RefundReasonStaff    = "staff"
)

// OrderPlaced announces an order that awaits its payment. Its stock is reserved and its voucher held. Amounts are in
// the minor unit of Currency.
type OrderPlaced struct {
	EventID   string    `json:"event_id"`
	OrderID   string    `json:"order_id"`
	AccountID string    `json:"account_id"`
	At        time.Time `json:"at"`
	Lines     []Line    `json:"lines"`
	Subtotal  int64     `json:"subtotal"`
	Discount  int64     `json:"discount"`
	Total     int64     `json:"total"`
	Currency  string    `json:"currency"`
	// VoucherCode is empty when the order uses no voucher.
	VoucherCode string `json:"voucher_code"`
}

// Line is a product of an order, at the price it was ordered at.
type Line struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
	UnitPrice int64  `json:"unit_price"`
}

// OrderPaid announces that an order was paid. Amounts are in the minor unit of Currency.
type OrderPaid struct {
	EventID   string    `json:"event_id"`
	OrderID   string    `json:"order_id"`
	AccountID string    `json:"account_id"`
	At        time.Time `json:"at"`
	PaymentID string    `json:"payment_id"`
	Lines     []Line    `json:"lines"`
	Subtotal  int64     `json:"subtotal"`
	Discount  int64     `json:"discount"`
	Total     int64     `json:"total"`
	Currency  string    `json:"currency"`
}

// OrderCancelled announces an order that was cancelled before it was paid.
type OrderCancelled struct {
	EventID   string    `json:"event_id"`
	OrderID   string    `json:"order_id"`
	AccountID string    `json:"account_id"`
	At        time.Time `json:"at"`
	// Reason is one of the Reason constants.
	Reason string `json:"reason"`
}

// OrderRefundRequested asks for the money of an order's payment to go back to the customer. Amount is in the minor unit
// of Currency.
type OrderRefundRequested struct {
	EventID   string    `json:"event_id"`
	OrderID   string    `json:"order_id"`
	PaymentID string    `json:"payment_id"`
	At        time.Time `json:"at"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	// Reason is one of the RefundReason constants.
	Reason string `json:"reason"`
}

// OrderRefunded announces that the money of a paid order went back after the order was cancelled, so what it sold and
// the voucher it used are given back too. Amount is in the minor unit of Currency.
type OrderRefunded struct {
	EventID   string    `json:"event_id"`
	OrderID   string    `json:"order_id"`
	AccountID string    `json:"account_id"`
	PaymentID string    `json:"payment_id"`
	At        time.Time `json:"at"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
}

// OrderShipped announces that a paid order left the store.
type OrderShipped struct {
	EventID   string    `json:"event_id"`
	OrderID   string    `json:"order_id"`
	AccountID string    `json:"account_id"`
	At        time.Time `json:"at"`
	// Tracking is how the shipment is followed.
	Tracking string `json:"tracking"`
}

// OrderDelivered announces that a shipped order reached its customer.
type OrderDelivered struct {
	EventID   string    `json:"event_id"`
	OrderID   string    `json:"order_id"`
	AccountID string    `json:"account_id"`
	At        time.Time `json:"at"`
	Lines     []Line    `json:"lines"`
}
