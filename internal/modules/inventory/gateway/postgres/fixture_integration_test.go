//go:build integration

package postgres_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) // whole seconds: Postgres keeps microseconds

// newPool is a pool on a database of the test's own, migrated with the real migrations.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testenv.Postgres(t, migrations.FS)
}

// countProduct records onHand units of a new product and returns its ID.
func countProduct(t *testing.T, pool *pgxpool.Pool, onHand int) string {
	t.Helper()
	productID := id.New()
	if _, err := postgres.NewStockRepo(pool).SetOnHand(t.Context(), productID, onHand); err != nil {
		t.Fatalf("SetOnHand = %v, want nil", err)
	}
	return productID
}

// newReservation is a held reservation of items for a new order, expiring at baseTime, that is not stored.
func newReservation(t *testing.T, items ...domain.Item) *domain.Reservation {
	t.Helper()
	reservation, err := domain.NewReservation(id.New(), items, baseTime)
	if err != nil {
		t.Fatalf("NewReservation = %v, want nil", err)
	}
	return reservation
}

// one is one unit of the product.
func one(productID string) domain.Item { return domain.Item{ProductID: productID, Quantity: 1} }

// announced returns the payloads of the events in the outbox, oldest first.
func announced(t *testing.T, pool *pgxpool.Pool) []contract.StockAvailable {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT payload FROM inventory_outbox ORDER BY created_at, id`)
	if err != nil {
		t.Fatalf("select events = %v, want nil", err)
	}
	events, err := pgx.CollectRows(rows, pgx.RowTo[contract.StockAvailable])
	if err != nil {
		t.Fatalf("read events = %v, want nil", err)
	}
	return events
}

// wantStock fails the test unless the product has onHand units, reserved of them reserved.
func wantStock(t *testing.T, pool *pgxpool.Pool, productID string, onHand, reserved int) {
	t.Helper()
	want := domain.Stock{ProductID: productID, OnHand: onHand, Reserved: reserved}
	if got, err := postgres.NewStockRepo(pool).ByProduct(t.Context(), productID); err != nil || got != want {
		t.Errorf("ByProduct = %+v, %v, want %+v", got, err, want)
	}
}
