// Package usecase runs the order use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// OrderRepository stores orders.
type OrderRepository interface {
	// Create stores a new order.
	Create(ctx context.Context, order *domain.Order) error
	// ByID returns the order with the given ID, or domain.ErrOrderNotFound.
	ByID(ctx context.Context, id string) (*domain.Order, error)
	// List returns the page of orders the query asks for, newest first, and the number of all it is a page of.
	List(ctx context.Context, query OrderQuery) (orders []domain.Order, total int, err error)
	// Update loads the order, applies change to it, saves it and returns it, as one step that concurrent updates of
	// the same order wait for. It returns domain.ErrOrderNotFound, and change's error without saving anything.
	Update(ctx context.Context, id string, change func(order *domain.Order) error) (*domain.Order, error)
	// Expired returns the IDs of at most limit pending orders whose time has run out at now, oldest first.
	Expired(ctx context.Context, now time.Time, limit int) ([]string, error)
	// HasDelivered reports whether an order of the account with the product was delivered.
	HasDelivered(ctx context.Context, accountID, productID string) (bool, error)
}

// OrderQuery asks for a page of orders: Limit at most, from Offset.
type OrderQuery struct {
	// AccountID is whose orders; empty means everyone's.
	AccountID string
	// State is that of the orders; empty means any.
	State  domain.State
	Limit  int
	Offset int
}

// Events announces what happened to orders to the other modules. An event is published only if the unit of work it is
// part of commits.
type Events interface {
	// Placed announces a new order.
	Placed(ctx context.Context, event contract.OrderPlaced) error
	// Paid announces an order that was paid.
	Paid(ctx context.Context, event contract.OrderPaid) error
	// Cancelled announces a cancelled order.
	Cancelled(ctx context.Context, event contract.OrderCancelled) error
	// RefundRequested asks for the money of an order's payment to go back.
	RefundRequested(ctx context.Context, event contract.OrderRefundRequested) error
	// Refunded announces a cancelled order whose money went back.
	Refunded(ctx context.Context, event contract.OrderRefunded) error
	// Shipped announces a shipped order.
	Shipped(ctx context.Context, event contract.OrderShipped) error
	// Delivered announces a delivered order.
	Delivered(ctx context.Context, event contract.OrderDelivered) error
}

// Inbox remembers the events the module has handled.
type Inbox interface {
	// Seen records the event with the given ID and reports whether it was recorded before.
	Seen(ctx context.Context, eventID string) (bool, error)
}

// UnitOfWork runs writes that succeed or fail together.
type UnitOfWork interface {
	// Do calls work with repositories that share one transaction. It commits when work returns nil, and rolls
	// back and returns work's error when it does not.
	Do(ctx context.Context, work func(repositories Repositories) error) error
}

// Repositories are the repositories of one unit of work.
type Repositories struct {
	Orders OrderRepository
	Events Events
	Inbox  Inbox
}

// Item is a product of a cart and how many units of it the customer wants.
type Item struct {
	ProductID string
	Quantity  int
}

// Carts holds what each customer means to order.
type Carts interface {
	// Items returns the products in the account's cart, none when it is empty.
	Items(ctx context.Context, accountID string) ([]Item, error)
}

// Product is a product as the store sells it now. Price is in the minor unit of Currency.
type Product struct {
	Name     string
	Price    int64
	Currency string
}

// Products tells what the store sells.
type Products interface {
	// Active returns the products among the given IDs that the store sells now, by their ID.
	Active(ctx context.Context, productIDs []string) (map[string]Product, error)
}

// Addresses holds where each customer has orders sent.
type Addresses interface {
	// Address returns the account's address with the given ID, or domain.ErrAddressNotFound.
	Address(ctx context.Context, accountID, addressID string) (domain.Address, error)
}

// Discount is what a voucher takes off an order. Code is the voucher's code as the store writes it.
type Discount struct {
	Code   string
	Amount int64
}

// HoldRequest asks to hold a use of the voucher with Code for an order.
type HoldRequest struct {
	Code      string
	AccountID string
	OrderID   string
	Subtotal  int64
	// ExpiresAt is when the use is given back unless the order was placed by then.
	ExpiresAt time.Time
}

// Vouchers gives discounts. A voucher that cannot be used is domain.ErrVoucherNotFound, domain.ErrVoucherNotApplicable,
// domain.ErrVoucherExhausted or domain.ErrVoucherAlreadyUsed.
type Vouchers interface {
	// Quote returns what the voucher with the code would take off subtotal now for the account.
	Quote(ctx context.Context, code, accountID string, subtotal int64) (Discount, error)
	// Hold holds a use of a voucher for an order and returns the discount.
	Hold(ctx context.Context, request HoldRequest) (Discount, error)
	// Release gives back what the order holds, unless the order was placed.
	Release(ctx context.Context, orderID string) error
}

// Stock reserves the units of orders.
type Stock interface {
	// Reserve holds the items for the order, all or none, until expiresAt unless the order was placed by then. It
	// returns a *domain.OutOfStockError naming the products that lack stock.
	Reserve(ctx context.Context, orderID string, items []Item, expiresAt time.Time) error
	// Release gives back what the order holds, unless the order was placed.
	Release(ctx context.Context, orderID string) error
}

// Clock provides the current time.
type Clock interface {
	// Now returns the current time in UTC, at the precision the store keeps, so a stored time reads back equal.
	Now() time.Time
}

// IDGenerator provides identifiers for new orders and events.
type IDGenerator interface {
	// NewID returns an identifier no other call returns, in the form the store accepts as an ID.
	NewID() string
}
