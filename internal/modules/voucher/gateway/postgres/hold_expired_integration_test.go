//go:build integration

package postgres_test

import (
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Expired lists the held uses past their expiry, oldest first and no more than asked for. The use of a placed order and
// one still in its time are not among them.
func TestHoldRepoExpired(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewHoldRepo(pool)
	addVoucher(t, pool, "MANY", 10, 1, baseTime)
	store := func(expiresAt time.Time) string {
		t.Helper()
		request := requestOf(id.New())
		request.ExpiresAt = expiresAt
		hold(t, repo, "MANY", request)
		return request.OrderID
	}
	due, overdue := store(baseTime), store(baseTime.Add(-time.Minute))
	store(baseTime.Add(time.Second))
	placed := store(baseTime.Add(-time.Hour))
	if err := repo.Update(t.Context(), placed, always((*domain.Hold).MarkOrdered)); err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}

	for limit, want := range map[int][]string{10: {overdue, due}, 1: {overdue}} {
		if got, err := repo.Expired(t.Context(), baseTime, limit); err != nil || !slices.Equal(got, want) {
			t.Errorf("Expired(limit %d) = %v, %v, want %v", limit, got, err, want)
		}
	}
}
