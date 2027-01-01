//go:build integration

package postgres_test

import (
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// RemoveStale removes the carts last changed at the given time or before with their items, empty ones too, as many as it
// may and the oldest first.
func TestCartRepoRemoveStale(t *testing.T) {
	pool := newPool(t)
	repo, productID := postgres.NewCartRepo(pool), id.New()
	oldest, emptied, older, fresh := id.New(), id.New(), id.New(), id.New()
	add := func(accountID string, quantity int, changedAt time.Time) {
		if _, err := repo.Update(t.Context(), accountID, set(productID, quantity, changedAt)); err != nil {
			t.Fatalf("Update = %v, want nil", err)
		}
	}
	add(older, 1, baseTime)
	add(fresh, 1, baseTime.Add(time.Second))
	add(emptied, 1, baseTime.Add(-time.Hour))
	add(emptied, 0, baseTime.Add(-time.Minute))
	add(oldest, 1, baseTime.Add(-2*time.Hour))

	for _, step := range []struct {
		name     string
		limit    int
		want     int
		wantLeft []string
	}{
		{name: "one at most", limit: 1, want: 1, wantLeft: []string{emptied, older, fresh}},
		{name: "all of them", limit: 10, want: 2, wantLeft: []string{fresh}},
		{name: "none left", limit: 10, wantLeft: []string{fresh}},
	} {
		removed, err := repo.RemoveStale(t.Context(), baseTime, step.limit)
		if err != nil || removed != step.want {
			t.Errorf("%s: RemoveStale = %d, %v, want %d", step.name, removed, err, step.want)
		}
		var left []string
		err = pool.QueryRow(t.Context(), `SELECT array_agg(account_id::text ORDER BY updated_at) FROM carts`).Scan(&left)
		if err != nil || !slices.Equal(left, step.wantLeft) {
			t.Errorf("%s: carts = %v, %v, want %v", step.name, left, err, step.wantLeft)
		}
	}

	var items int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM cart_items`).Scan(&items); err != nil || items != 1 {
		t.Errorf("items = %d, %v, want the one of the fresh cart", items, err)
	}
}

// RemoveStale passes over a stale cart that its customer is changing, which stays with what they added.
func TestCartRepoRemoveStaleConcurrently(t *testing.T) {
	repo := postgres.NewCartRepo(newPool(t))
	accountID, productID := id.New(), id.New()
	if _, err := repo.Update(t.Context(), accountID, set(productID, 1, baseTime)); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}

	_, err := repo.Update(t.Context(), accountID, func(cart *domain.Cart) error {
		removed, err := repo.RemoveStale(t.Context(), baseTime, 10)
		if err != nil || removed != 0 {
			t.Errorf("RemoveStale = %d, %v, want 0 while the cart changes", removed, err)
		}
		return cart.Set(productID, 2, baseTime.Add(time.Hour))
	})
	if err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}

	if removed, err := repo.RemoveStale(t.Context(), baseTime, 10); err != nil || removed != 0 {
		t.Errorf("RemoveStale = %d, %v, want 0 once the cart changed", removed, err)
	}
	wantLines(t, repo, accountID, domain.Line{ProductID: productID, Quantity: 2, AddedAt: baseTime})
}
