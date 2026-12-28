//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A unit of work records the event with the change it makes: together when the work succeeds, neither when it fails.
func TestUnitOfWork(t *testing.T) {
	pool := newPool(t)
	repo, unit := postgres.NewCartRepo(pool), postgres.NewUnitOfWork(pool)
	accountID, productID, eventID := id.New(), id.New(), id.New()
	if _, err := repo.Update(t.Context(), accountID, set(productID, 2, baseTime)); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}
	errLate := errors.New("late failure")

	for _, step := range []struct {
		name         string
		fail         error
		wantSeen     bool
		wantQuantity int
	}{
		{name: "a failed unit", fail: errLate, wantQuantity: 2},
		{name: "the event delivered again", wantQuantity: 1},
		{name: "the event delivered a third time", wantSeen: true, wantQuantity: 1},
	} {
		var seen bool
		err := unit.Do(t.Context(), func(repositories usecase.Repositories) error {
			var err error
			if seen, err = repositories.Inbox.Seen(t.Context(), eventID); err != nil || seen {
				return err
			}
			_, err = repositories.Carts.Update(t.Context(), accountID, set(productID, 1, baseTime))
			if err != nil {
				return err
			}
			return step.fail
		})

		if !errors.Is(err, step.fail) || seen != step.wantSeen {
			t.Errorf("%s: Do = %v, seen %t, want %v, %t", step.name, err, seen, step.fail, step.wantSeen)
		}
		wantLines(t, repo, accountID, domain.Line{ProductID: productID, Quantity: step.wantQuantity, AddedAt: baseTime})
	}
}
