//go:build integration

package postgres_test

import (
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Expired lists the held reservations past their expiry, oldest first and no more than asked for. A placed order and a
// reservation still in its time are not among them.
func TestReservationRepoExpired(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewReservationRepo(pool)
	productID := countProduct(t, pool, 10)
	store := func(expiresAt time.Time) string {
		t.Helper()
		reservation, err := domain.NewReservation(id.New(), []domain.Item{one(productID)}, expiresAt)
		if err != nil {
			t.Fatalf("NewReservation = %v, want nil", err)
		}
		if err := repo.Create(t.Context(), reservation); err != nil {
			t.Fatalf("Create = %v, want nil", err)
		}
		return reservation.Stored().OrderID
	}
	due, overdue := store(baseTime), store(baseTime.Add(-time.Minute))
	store(baseTime.Add(time.Second))
	placed := store(baseTime.Add(-time.Hour))
	_, err := repo.Update(t.Context(), placed, func(reservation *domain.Reservation) error {
		reservation.MarkOrdered()
		return nil
	})
	if err != nil {
		t.Fatalf("Update = %v, want nil", err)
	}

	for limit, want := range map[int][]string{10: {overdue, due}, 1: {overdue}} {
		if got, err := repo.Expired(t.Context(), baseTime, limit); err != nil || !slices.Equal(got, want) {
			t.Errorf("Expired(limit %d) = %v, %v, want %v", limit, got, err, want)
		}
	}
}
