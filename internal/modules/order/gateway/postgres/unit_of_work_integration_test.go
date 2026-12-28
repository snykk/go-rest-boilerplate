//go:build integration

package postgres_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A unit of work stores an order and the event that announces it together, or neither.
func TestUnitOfWork(t *testing.T) {
	pool := newPool(t)
	unit := postgres.NewUnitOfWork(pool)
	order := newOrder(t, id.New(), baseTime)
	event := contract.OrderPlaced{
		EventID:   id.New(),
		OrderID:   order.Stored().ID,
		AccountID: order.Stored().AccountID,
		At:        baseTime,
		Lines:     []contract.Line{{ProductID: id.New(), Quantity: 2, UnitPrice: 1250}},
		Subtotal:  2500,
		Total:     2500,
		Currency:  "USD",
	}
	errLate := errors.New("late failure")

	for _, step := range []struct {
		name       string
		fail       error
		wantOrder  error
		wantEvents int
	}{
		{name: "a failed unit", fail: errLate, wantOrder: domain.ErrOrderNotFound},
		{name: "a unit that commits", wantEvents: 1},
	} {
		err := unit.Do(t.Context(), func(repositories usecase.Repositories) error {
			if err := repositories.Orders.Create(t.Context(), order); err != nil {
				return err
			}
			if err := repositories.Events.Placed(t.Context(), event); err != nil {
				return err
			}
			return step.fail
		})
		if !errors.Is(err, step.fail) {
			t.Fatalf("%s: Do = %v, want %v", step.name, err, step.fail)
		}

		_, err = postgres.NewOrderRepo(pool).ByID(t.Context(), event.OrderID)
		if !errors.Is(err, step.wantOrder) {
			t.Errorf("%s: ByID = %v, want %v", step.name, err, step.wantOrder)
		}
		var events int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM order_outbox`).Scan(&events); err != nil {
			t.Fatalf("%s: count events = %v, want nil", step.name, err)
		}
		if events != step.wantEvents {
			t.Errorf("%s: events = %d, want %d", step.name, events, step.wantEvents)
		}
	}
}

// Each event waits in the outbox under its own ID and type, with its struct as the payload.
func TestEvents(t *testing.T) {
	pool := newPool(t)
	orderID := id.New()
	placed := contract.OrderPlaced{EventID: id.New(), OrderID: orderID, At: baseTime, Lines: []contract.Line{}}
	cancelled := contract.OrderCancelled{EventID: id.New(), OrderID: orderID, At: baseTime, Reason: "expired"}
	err := pgx.BeginFunc(t.Context(), pool, func(transaction pgx.Tx) error {
		events := postgres.NewEvents(transaction)
		return errors.Join(events.Placed(t.Context(), placed), events.Cancelled(t.Context(), cancelled))
	})
	if err != nil {
		t.Fatalf("append = %v, want nil", err)
	}

	for _, want := range []struct {
		id        string
		eventType string
		event     any
		stored    any
	}{
		{id: placed.EventID, eventType: "order.placed", event: &placed, stored: &contract.OrderPlaced{}},
		{id: cancelled.EventID, eventType: "order.cancelled", event: &cancelled, stored: &contract.OrderCancelled{}},
	} {
		var eventType string
		var payload []byte
		var at time.Time
		err := pool.QueryRow(t.Context(), `SELECT type, payload, created_at FROM order_outbox WHERE id = $1`, want.id).
			Scan(&eventType, &payload, &at)
		if err != nil {
			t.Fatalf("select event = %v, want nil", err)
		}
		if err := json.Unmarshal(payload, want.stored); err != nil {
			t.Fatalf("payload %s = %v, want the event", payload, err)
		}
		if eventType != want.eventType || !at.Equal(baseTime) || !reflect.DeepEqual(want.stored, want.event) {
			t.Errorf("event = %s at %v %+v, want %s at %v %+v",
				eventType, at, want.stored, want.eventType, baseTime, want.event)
		}
	}
}
