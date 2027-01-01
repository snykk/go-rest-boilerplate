//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A unit of work records the event it handles and the one it announces with the change it makes: together when the work
// succeeds, none of them when it fails.
func TestUnitOfWork(t *testing.T) {
	pool := newPool(t)
	unit := postgres.NewUnitOfWork(pool)
	productID, eventID := countProduct(t, pool, 1), id.New()
	reservation := newReservation(t, one(productID))
	if err := postgres.NewReservationRepo(pool).Create(t.Context(), reservation); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}
	event := contract.StockAvailable{EventID: id.New(), ProductID: productID, At: baseTime, Available: 1}
	errLate := errors.New("late failure")

	for _, step := range []struct {
		name         string
		fail         error
		wantSeen     bool
		wantReserved int
		wantEvents   int
	}{
		{name: "a failed unit", fail: errLate, wantReserved: 1},
		{name: "the event delivered again", wantEvents: 1},
		{name: "the event delivered a third time", wantSeen: true, wantEvents: 1},
	} {
		var seen bool
		err := unit.Do(t.Context(), func(repositories usecase.Repositories) error {
			var err error
			if seen, err = repositories.Inbox.Seen(t.Context(), eventID); err != nil || seen {
				return err
			}
			cancel := func(r *domain.Reservation) error {
				r.Cancel()
				return nil
			}
			if _, err := repositories.Reservations.Update(t.Context(), reservation.Stored().OrderID, cancel); err != nil {
				return err
			}
			if err := repositories.Events.StockAvailable(t.Context(), event); err != nil {
				return err
			}
			return step.fail
		})

		if !errors.Is(err, step.fail) || seen != step.wantSeen {
			t.Errorf("%s: Do = %v, seen %t, want %v, %t", step.name, err, seen, step.fail, step.wantSeen)
		}
		wantStock(t, pool, productID, 1, step.wantReserved)
		if got := len(announced(t, pool)); got != step.wantEvents {
			t.Errorf("%s: events = %d, want %d", step.name, got, step.wantEvents)
		}
	}
}
