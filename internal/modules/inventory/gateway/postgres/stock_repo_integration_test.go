//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A count replaces the units on hand and keeps the reserved ones, even when fewer are left. A product never counted is
// not found.
func TestStockRepo(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewStockRepo(pool)
	productID := countProduct(t, pool, 5)
	wantStock(t, pool, productID, 5, 0)
	reservation := newReservation(t, domain.Item{ProductID: productID, Quantity: 3})
	if err := postgres.NewReservationRepo(pool).Create(t.Context(), reservation); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}

	want := domain.Stock{ProductID: productID, OnHand: 2, Reserved: 3}
	if got, err := repo.SetOnHand(t.Context(), productID, 2); err != nil || got != want {
		t.Errorf("SetOnHand = %+v, %v, want %+v", got, err, want)
	}
	if _, err := repo.ByProduct(t.Context(), id.New()); !errors.Is(err, domain.ErrProductNotFound) {
		t.Errorf("ByProduct of a product never counted = %v, want %v", err, domain.ErrProductNotFound)
	}
}
