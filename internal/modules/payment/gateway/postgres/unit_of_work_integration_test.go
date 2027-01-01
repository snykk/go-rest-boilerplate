//go:build integration

package postgres_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A unit of work settles a payment, remembers the provider's event and stores its own together, or none of them.
func TestUnitOfWork(t *testing.T) {
	pool := newPool(t)
	repo, unit := postgres.NewPaymentRepo(pool), postgres.NewUnitOfWork(pool)
	paymentID := addProcessing(t, repo, newPayment(id.New(), id.New(), baseTime), "pi_1")
	event := contract.PaymentSucceeded{EventID: id.New(), PaymentID: paymentID, At: baseTime, Amount: 2250}
	errLate := errors.New("late failure")

	for _, step := range []struct {
		name       string
		fail       error
		wantSeen   bool
		wantState  domain.State
		wantEvents int
	}{
		{name: "a failed unit", fail: errLate, wantState: domain.StateProcessing},
		{name: "a unit that commits", wantState: domain.StateSucceeded, wantEvents: 1},
		{name: "the same event again", wantSeen: true, wantState: domain.StateSucceeded, wantEvents: 1},
	} {
		err := unit.Do(t.Context(), func(repositories usecase.Repositories) error {
			seen, err := repositories.WebhookEvents.Seen(t.Context(), "evt_1")
			if err != nil || seen != step.wantSeen {
				t.Errorf("%s: Seen = %t, %v, want %t", step.name, seen, err, step.wantSeen)
			}
			if err != nil || seen {
				return err
			}
			if _, err := repositories.Payments.Update(t.Context(), paymentID, (*domain.Payment).Succeed); err != nil {
				return err
			}
			if err := repositories.Events.Succeeded(t.Context(), event); err != nil {
				return err
			}
			return step.fail
		})
		if !errors.Is(err, step.fail) {
			t.Fatalf("%s: Do = %v, want %v", step.name, err, step.fail)
		}

		payment, err := repo.ByIntent(t.Context(), "pi_1")
		if err != nil || payment.Stored().State != step.wantState {
			t.Errorf("%s: payment = %+v, %v, want it %s", step.name, payment, err, step.wantState)
		}
		var events int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM payment_outbox`).Scan(&events); err != nil {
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
	orderID, paymentID := id.New(), id.New()
	succeeded := contract.PaymentSucceeded{
		EventID:   id.New(),
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Amount:    2250,
		Currency:  "USD",
	}
	failed := contract.PaymentFailed{
		EventID:   id.New(),
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Reason:    "card_declined",
	}
	refunded := contract.RefundSucceeded{
		EventID:   id.New(),
		RefundID:  id.New(),
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Amount:    2250,
		Currency:  "USD",
	}
	givenUp := contract.RefundFailed{
		EventID:   id.New(),
		RefundID:  id.New(),
		PaymentID: paymentID,
		OrderID:   orderID,
		At:        baseTime,
		Amount:    2250,
		Currency:  "USD",
		Reason:    contract.FailureRefused,
	}
	err := pgx.BeginFunc(t.Context(), pool, func(transaction pgx.Tx) error {
		events := postgres.NewEvents(transaction)
		return errors.Join(events.Succeeded(t.Context(), succeeded), events.Failed(t.Context(), failed),
			events.RefundSucceeded(t.Context(), refunded), events.RefundFailed(t.Context(), givenUp))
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
		{id: succeeded.EventID, eventType: "payment.succeeded", event: &succeeded, stored: &contract.PaymentSucceeded{}},
		{id: failed.EventID, eventType: "payment.failed", event: &failed, stored: &contract.PaymentFailed{}},
		{id: refunded.EventID, eventType: "payment.refund_succeeded", event: &refunded, stored: &contract.RefundSucceeded{}},
		{id: givenUp.EventID, eventType: "payment.refund_failed", event: &givenUp, stored: &contract.RefundFailed{}},
	} {
		var eventType string
		var payload []byte
		var at time.Time
		err := pool.QueryRow(t.Context(), `SELECT type, payload, created_at FROM payment_outbox WHERE id = $1`, want.id).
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
