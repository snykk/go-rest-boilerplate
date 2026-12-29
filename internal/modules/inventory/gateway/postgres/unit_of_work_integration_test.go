//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A unit of work records the event with the change it makes: together when the work succeeds, neither when it fails.
func TestUnitOfWork(t *testing.T) {
	pool := newPool(t)
	unit := postgres.NewUnitOfWork(pool)
	productID, eventID := countProduct(t, pool, 1), id.New()
	reservation := newReservation(t, one(productID))
	if err := postgres.NewReservationRepo(pool).Create(t.Context(), reservation); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}
	errLate := errors.New("late failure")

	for _, step := range []struct {
		name         string
		fail         error
		wantSeen     bool
		wantReserved int
	}{
		{name: "a failed unit", fail: errLate, wantReserved: 1},
		{name: "the event delivered again"},
		{name: "the event delivered a third time", wantSeen: true},
	} {
		var seen bool
		err := unit.Do(t.Context(), func(repositories usecase.Repositories) error {
			var err error
			if seen, err = repositories.Inbox.Seen(t.Context(), eventID); err != nil {
				return err
			}
			cancel := func(r *domain.Reservation) error {
				r.Cancel()
				return nil
			}
			if err := repositories.Reservations.Update(t.Context(), reservation.Stored().OrderID, cancel); err != nil {
				return err
			}
			return step.fail
		})

		if !errors.Is(err, step.fail) || seen != step.wantSeen {
			t.Errorf("%s: Do = %v, seen %t, want %v, %t", step.name, err, seen, step.fail, step.wantSeen)
		}
		wantStock(t, pool, productID, 1, step.wantReserved)
	}
}
