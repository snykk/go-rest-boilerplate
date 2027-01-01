//go:build integration

package postgres_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// An event waits in the outbox under its own ID and type, with its struct as the payload.
func TestEvents(t *testing.T) {
	pool := newPool(t)
	want := contract.StockAvailable{EventID: id.New(), ProductID: id.New(), At: baseTime, Available: 3}
	err := pgx.BeginFunc(t.Context(), pool, func(transaction pgx.Tx) error {
		return postgres.NewEvents(transaction).StockAvailable(t.Context(), want)
	})
	if err != nil {
		t.Fatalf("StockAvailable = %v, want nil", err)
	}

	var eventType string
	var got contract.StockAvailable
	var at time.Time
	err = pool.QueryRow(t.Context(),
		`SELECT type, payload, created_at FROM inventory_outbox WHERE id = $1`, want.EventID).Scan(&eventType, &got, &at)
	if err != nil {
		t.Fatalf("select event = %v, want nil", err)
	}
	if eventType != "stock.available" || !at.Equal(baseTime) || got != want {
		t.Errorf("event = %s at %v %+v, want stock.available at %v %+v", eventType, at, got, baseTime, want)
	}
}
