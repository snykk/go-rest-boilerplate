//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A unit of work records the event with the change it makes: together when the work succeeds, neither when it fails.
func TestUnitOfWork(t *testing.T) {
	pool := newPool(t)
	unit := postgres.NewUnitOfWork(pool)
	addVoucher(t, pool, "ONCE", 1, 1, baseTime)
	request, eventID := requestOf(id.New()), id.New()
	hold(t, postgres.NewHoldRepo(pool), "ONCE", request)
	errLate := errors.New("late failure")

	for _, step := range []struct {
		name     string
		fail     error
		wantSeen bool
		wantHeld int
	}{
		{name: "a failed unit", fail: errLate, wantHeld: 1},
		{name: "the event delivered again"},
		{name: "the event delivered a third time", wantSeen: true},
	} {
		var seen bool
		err := unit.Do(t.Context(), func(repositories usecase.Repositories) error {
			var err error
			if seen, err = repositories.Inbox.Seen(t.Context(), eventID); err != nil {
				return err
			}
			err = repositories.Holds.Update(t.Context(), request.OrderID, always((*domain.Hold).Cancel))
			if err != nil {
				return err
			}
			return step.fail
		})

		if !errors.Is(err, step.fail) || seen != step.wantSeen {
			t.Errorf("%s: Do = %v, seen %t, want %v, %t", step.name, err, seen, step.fail, step.wantSeen)
		}
		wantUse(t, pool, "ONCE", step.wantHeld, 0)
	}
}
