package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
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
		logs:         &bytes.Buffer{},
	}
	f.stockUseCase = usecase.NewStockUsecase(f.stock, f.products)
	f.reservationUseCase = usecase.NewReservationUsecase(usecase.ReservationDeps{
		Reservations: f.reservations,
		Unit:         directUnit{repositories: usecase.Repositories{Reservations: f.reservations, Inbox: f.inbox}},
		Clock:        fixedClock{},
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

// expectUpdate makes the store hold reservation and apply the change it is given to it, as a repository does.
func (f *fixture) expectUpdate(reservation *domain.Reservation) {
	f.reservations.EXPECT().Update(gomock.Any(), orderID, gomock.Any()).
		DoAndReturn(func(_ context.Context, _ string, change func(reservation *domain.Reservation) error) error {
			return change(reservation)
		})
}
