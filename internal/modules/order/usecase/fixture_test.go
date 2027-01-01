package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

const (
	accountID = "account-1"
	addressID = "address-1"
	// orderID is the first ID a use case makes, and eventID the second.
	orderID = "id-1"
	eventID = "id-2"
	window  = 15 * time.Minute
)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// countingIDs returns id-1, id-2 and so on.
type countingIDs struct{ made int }

func (c *countingIDs) NewID() string {
	c.made++
	return "id-" + strconv.Itoa(c.made)
}

// directUnit runs work on the fixture's repositories, without a transaction, and then fails with fail.
type directUnit struct {
	repositories usecase.Repositories
	fail         error
}

func (u *directUnit) Do(_ context.Context, work func(repositories usecase.Repositories) error) error {
	if err := work(u.repositories); err != nil {
		return err
	}
	return u.fail
}

// fixture is the order use cases over mocks, at baseTime, with a payment window of 15 minutes and pages of 2 orders by
// default and 5 at most. They log into logs.
type fixture struct {
	orders    *MockOrderRepository
	events    *MockEvents
	inbox     *MockInbox
	carts     *MockCarts
	products  *MockProducts
	addresses *MockAddresses
	vouchers  *MockVouchers
	stock     *MockStock
	unit      *directUnit
	logs      *bytes.Buffer
	useCase   *usecase.OrderUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		orders:    NewMockOrderRepository(controller),
		events:    NewMockEvents(controller),
		inbox:     NewMockInbox(controller),
		carts:     NewMockCarts(controller),
		products:  NewMockProducts(controller),
		addresses: NewMockAddresses(controller),
		vouchers:  NewMockVouchers(controller),
		stock:     NewMockStock(controller),
		logs:      &bytes.Buffer{},
	}
	f.unit = &directUnit{repositories: usecase.Repositories{Orders: f.orders, Events: f.events, Inbox: f.inbox}}
	f.useCase = usecase.NewOrderUsecase(usecase.OrderDeps{
		Orders:        f.orders,
		Unit:          f.unit,
		Carts:         f.carts,
		Products:      f.products,
		Addresses:     f.addresses,
		Vouchers:      f.vouchers,
		Stock:         f.stock,
		Clock:         fixedClock{},
		IDs:           &countingIDs{},
		Log:           slog.New(slog.NewJSONHandler(f.logs, nil)),
		PaymentWindow: window,
		PageSize:      usecase.PageSize{Default: 2, Max: 5},
	})
	return f
}

// cartItems are two mugs and a teapot, 5000 in all at the prices of catalogProducts.
func cartItems() []usecase.Item {
	return []usecase.Item{{ProductID: "mug", Quantity: 2}, {ProductID: "teapot", Quantity: 1}}
}

func catalogProducts() map[string]usecase.Product {
	return map[string]usecase.Product{
		"mug":    {Name: "Mug", Price: 1250, Currency: "USD"},
		"teapot": {Name: "Teapot", Price: 2500, Currency: "USD"},
	}
}

// expectCart makes the account's cart hold cartItems, all of them sold.
func (f *fixture) expectCart() {
	f.carts.EXPECT().Items(gomock.Any(), accountID).Return(cartItems(), nil)
	f.products.EXPECT().Active(gomock.Any(), []string{"mug", "teapot"}).Return(catalogProducts(), nil)
}

// cartLines are the lines of an order of cartItems.
func cartLines() []domain.Line {
	return []domain.Line{
		{ProductID: "mug", Name: "Mug", Quantity: 2, UnitPrice: 1250},
		{ProductID: "teapot", Name: "Teapot", Quantity: 1, UnitPrice: 2500},
	}
}

// cartLineViews are cartLines as the use cases return them.
func cartLineViews() []usecase.LineView {
	return []usecase.LineView{
		{ProductID: "mug", Name: "Mug", Quantity: 2, UnitPrice: 1250, Total: 2500},
		{ProductID: "teapot", Name: "Teapot", Quantity: 1, UnitPrice: 2500, Total: 2500},
	}
}

func addressFixture() domain.Address {
	return domain.Address{Recipient: "Ada Lovelace", Street: "12 St James's Square", City: "London"}
}

// orderIn is the account's order of cartItems in state, expiring at expiresAt. One past its payment has payment-1.
func orderIn(state domain.State, expiresAt time.Time) *domain.Order {
	paymentID := "payment-1"
	if state == domain.StatePending || state == domain.StateCancelled {
		paymentID = ""
	}
	return domain.RestoreOrder(domain.OrderStored{
		ID:        orderID,
		AccountID: accountID,
		State:     state,
		Lines:     cartLines(),
		Currency:  "USD",
		Subtotal:  5000,
		Total:     5000,
		Address:   addressFixture(),
		PaymentID: paymentID,
		PlacedAt:  expiresAt.Add(-window),
		ExpiresAt: expiresAt,
		History:   []domain.HistoryEntry{{State: domain.StatePending, At: expiresAt.Add(-window)}},
	})
}

// expectUpdate makes the store keep order and apply the change it is given to it, as a repository does.
func (f *fixture) expectUpdate(order *domain.Order) {
	id := order.Stored().ID
	f.orders.EXPECT().Update(gomock.Any(), id, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, change func(order *domain.Order) error) (*domain.Order, error) {
			if err := change(order); err != nil {
				return nil, err
			}
			return order, nil
		})
}
