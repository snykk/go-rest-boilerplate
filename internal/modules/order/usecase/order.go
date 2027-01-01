package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// OrderView is an order as the use cases return it. Amounts are in the minor unit of Currency.
type OrderView struct {
	ID          string
	AccountID   string
	State       domain.State
	Lines       []LineView
	Currency    string
	Subtotal    int64
	VoucherCode string
	Discount    int64
	Total       int64
	Address     domain.Address
	PaymentID   string
	Tracking    string
	PlacedAt    time.Time
	ExpiresAt   time.Time
	History     []domain.HistoryEntry
}

// LineView is a product of an order or of a preview, at the price it is ordered at.
type LineView struct {
	ProductID string
	Name      string
	Quantity  int
	UnitPrice int64
	Total     int64
}

// Caller is who asks for an order: a customer, who sees only their own, or staff, who see everyone's.
type Caller struct {
	AccountID string
	Staff     bool
}

func (c Caller) maySee(order *domain.Order) bool { return c.Staff || order.OwnedBy(c.AccountID) }

// OrderDeps are the ports and the settings an OrderUsecase works with.
type OrderDeps struct {
	Orders    OrderRepository
	Unit      UnitOfWork
	Carts     Carts
	Products  Products
	Addresses Addresses
	Vouchers  Vouchers
	Stock     Stock
	Clock     Clock
	IDs       IDGenerator
	Log       *slog.Logger
	// PaymentWindow is how long a customer has to pay an order before it is cancelled.
	PaymentWindow time.Duration
	PageSize      PageSize
}

// PageSize bounds the number of orders a list returns.
type PageSize struct {
	// Default is used when a list asks for no page size.
	Default int
	// Max is the most orders a list returns.
	Max int
}

// OrderUsecase runs the use cases on orders. It is safe for concurrent use when its ports are.
type OrderUsecase struct {
	deps OrderDeps
}

// NewOrderUsecase returns an OrderUsecase working with deps.
func NewOrderUsecase(deps OrderDeps) *OrderUsecase {
	return &OrderUsecase{deps: deps}
}

func viewOf(order *domain.Order) OrderView {
	stored := order.Stored()
	return OrderView{
		ID:          stored.ID,
		AccountID:   stored.AccountID,
		State:       stored.State,
		Lines:       lineViewsOf(stored.Lines),
		Currency:    stored.Currency,
		Subtotal:    stored.Subtotal,
		VoucherCode: stored.VoucherCode,
		Discount:    stored.Discount,
		Total:       stored.Total,
		Address:     stored.Address,
		PaymentID:   stored.PaymentID,
		Tracking:    stored.Tracking,
		PlacedAt:    stored.PlacedAt,
		ExpiresAt:   stored.ExpiresAt,
		History:     stored.History,
	}
}

func lineViewsOf(lines []domain.Line) []LineView {
	views := make([]LineView, len(lines))
	for i, line := range lines {
		views[i] = LineView{
			ProductID: line.ProductID,
			Name:      line.Name,
			Quantity:  line.Quantity,
			UnitPrice: line.UnitPrice,
			Total:     line.Total(),
		}
	}
	return views
}

func eventLinesOf(lines []domain.Line) []contract.Line {
	announced := make([]contract.Line, len(lines))
	for i, line := range lines {
		announced[i] = contract.Line{ProductID: line.ProductID, Quantity: line.Quantity, UnitPrice: line.UnitPrice}
	}
	return announced
}

// pricedCart is a cart at the prices of now.
type pricedCart struct {
	items    []Item
	lines    []domain.Line
	currency string
	subtotal int64
}

// priceCart returns the account's cart at the prices of now. It returns domain.ErrCartEmpty, or a
// *domain.ProductUnavailableError naming the products the store no longer sells.
func (u *OrderUsecase) priceCart(ctx context.Context, accountID string) (pricedCart, error) {
	items, err := u.deps.Carts.Items(ctx, accountID)
	if err != nil {
		return pricedCart{}, err
	}
	if len(items) == 0 {
		return pricedCart{}, domain.ErrCartEmpty
	}
	productIDs := make([]string, len(items))
	for i, item := range items {
		productIDs[i] = item.ProductID
	}
	products, err := u.deps.Products.Active(ctx, productIDs)
	if err != nil {
		return pricedCart{}, err
	}

	cart := pricedCart{items: items}
	var unavailable []string
	for _, item := range items {
		product, sold := products[item.ProductID]
		if !sold {
			unavailable = append(unavailable, item.ProductID)
			continue
		}
		cart.currency = product.Currency
		cart.lines = append(cart.lines, domain.Line{
			ProductID: item.ProductID,
			Name:      product.Name,
			Quantity:  item.Quantity,
			UnitPrice: product.Price,
		})
	}
	if len(unavailable) > 0 {
		return pricedCart{}, &domain.ProductUnavailableError{ProductIDs: unavailable}
	}
	cart.subtotal = domain.Subtotal(cart.lines)
	return cart, nil
}

// cancel applies change to the order and announces that it was cancelled for reason, both or neither. When change
// returns false, nothing changed and nothing is announced.
func (u *OrderUsecase) cancel(
	ctx context.Context, orderID, reason string, change func(order *domain.Order, now time.Time) (bool, error),
) (order *domain.Order, cancelled bool, err error) {
	now := u.deps.Clock.Now()
	err = u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		var err error
		order, err = repositories.Orders.Update(ctx, orderID, func(order *domain.Order) error {
			var err error
			cancelled, err = change(order, now)
			return err
		})
		if err != nil || !cancelled {
			return err
		}
		return repositories.Events.Cancelled(ctx, contract.OrderCancelled{
			EventID:   u.deps.IDs.NewID(),
			OrderID:   orderID,
			AccountID: order.Stored().AccountID,
			At:        now,
			Reason:    reason,
		})
	})
	if err != nil {
		return nil, false, err
	}
	return order, cancelled, nil
}

// transition applies change to the order and then announces the changed order, both or neither.
func (u *OrderUsecase) transition(
	ctx context.Context, orderID string, change func(order *domain.Order, now time.Time) error,
	announce func(events Events, order domain.OrderStored, now time.Time) error,
) (OrderView, error) {
	now := u.deps.Clock.Now()
	var changed *domain.Order
	err := u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		var err error
		changed, err = repositories.Orders.Update(ctx, orderID, func(order *domain.Order) error {
			return change(order, now)
		})
		if err != nil {
			return err
		}
		return announce(repositories.Events, changed.Stored(), now)
	})
	if err != nil {
		return OrderView{}, err
	}
	return viewOf(changed), nil
}
