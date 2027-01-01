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

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

const (
	productID = "product-1"
	orderID   = "order-1"
)

// errStoreDown is a store failing on its own: a connection it cannot make.
var errStoreDown = errors.New("dial tcp: connection refused")

// placed is an event about the order.
var placed = usecase.OrderEvent{ID: "event-1", OrderID: orderID}

// fixedClock is always at baseTime.
type fixedClock struct{}

func (fixedClock) Now() time.Time { return baseTime }

// countingIDs returns id-1, id-2 and so on.
type countingIDs struct{ made int }

func (c *countingIDs) NewID() string {
	c.made++
	return "id-" + strconv.Itoa(c.made)
}

// directUnit runs work on the fixture's repositories, without a transaction.
type directUnit struct{ repositories usecase.Repositories }

func (u directUnit) Do(_ context.Context, work func(repositories usecase.Repositories) error) error {
	return work(u.repositories)
}

// fixture is the use cases of the inventory over mocks, at baseTime. They log into logs, at DEBUG and above.
type fixture struct {
	stock              *MockStockRepository
	products           *MockProducts
	reservations       *MockReservationRepository
	inbox              *MockInbox
	events             *MockEvents
	logs               *bytes.Buffer
	stockUseCase       *usecase.StockUsecase
	reservationUseCase *usecase.ReservationUsecase
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	controller := gomock.NewController(t)
	f := &fixture{
		stock:        NewMockStockRepository(controller),
		products:     NewMockProducts(controller),
		reservations: NewMockReservationRepository(controller),
		inbox:        NewMockInbox(controller),
		events:       NewMockEvents(controller),
		logs:         &bytes.Buffer{},
	}
	unit := directUnit{repositories: usecase.Repositories{
		Stock:        f.stock,
		Reservations: f.reservations,
		Inbox:        f.inbox,
		Events:       f.events,
	}}
	f.stockUseCase = usecase.NewStockUsecase(usecase.StockDeps{
		Stock:    f.stock,
		Products: f.products,
		Unit:     unit,
		Clock:    fixedClock{},
		IDs:      &countingIDs{},
	})
	f.reservationUseCase = usecase.NewReservationUsecase(usecase.ReservationDeps{
		Reservations: f.reservations,
		Unit:         unit,
		Clock:        fixedClock{},
		IDs:          &countingIDs{},
		Log:          slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return f
}

// reservationIn is the order's reservation in state, expiring at baseTime.
func reservationIn(state domain.ReservationState) *domain.Reservation {
	return domain.RestoreReservation(domain.ReservationStored{
		OrderID:   orderID,
		Items:     []domain.Item{{ProductID: productID, Quantity: 2}},
		State:     state,
		ExpiresAt: baseTime,
	})
}

// expectUpdate makes the store hold reservation and apply the change it is given to it, as a repository does, with
// updates as what that did to the stock.
func (f *fixture) expectUpdate(reservation *domain.Reservation, updates ...domain.StockUpdate) {
	f.reservations.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, change func(*domain.Reservation) error) ([]domain.StockUpdate, error) {
			if err := change(reservation); err != nil {
				return nil, err
			}
			return updates, nil
		})
}

// counted is a change of the product's units on hand, with reserved ones that stay.
func counted(productID string, before, after, reserved int) domain.StockUpdate {
	return domain.StockUpdate{
		Before: domain.Stock{ProductID: productID, OnHand: before, Reserved: reserved},
		After:  domain.Stock{ProductID: productID, OnHand: after, Reserved: reserved},
	}
}
