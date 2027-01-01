//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A count replaces the units on hand, keeps the reserved ones, even when fewer are left, and returns the stock before
// and after, that of a product never counted being none. Such a product is not found.
func TestStockRepo(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewStockRepo(pool)
	productID := countProduct(t, pool, 5)
	wantStock(t, pool, productID, 5, 0)
	reservation := newReservation(t, domain.Item{ProductID: productID, Quantity: 3})
	if err := postgres.NewReservationRepo(pool).Create(t.Context(), reservation); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}

	want := domain.StockUpdate{
		Before: domain.Stock{ProductID: productID, OnHand: 5, Reserved: 3},
		After:  domain.Stock{ProductID: productID, OnHand: 2, Reserved: 3},
	}
	if got, err := repo.SetOnHand(t.Context(), productID, 2); err != nil || got != want {
		t.Errorf("SetOnHand = %+v, %v, want %+v", got, err, want)
	}
	wantStock(t, pool, productID, 2, 3)

	other := id.New()
	if _, err := repo.ByProduct(t.Context(), other); !errors.Is(err, domain.ErrProductNotFound) {
		t.Errorf("ByProduct of a product never counted = %v, want %v", err, domain.ErrProductNotFound)
	}
	want = domain.StockUpdate{
		Before: domain.Stock{ProductID: other},
		After:  domain.Stock{ProductID: other, OnHand: 4},
	}
	if got, err := repo.SetOnHand(t.Context(), other, 4); err != nil || got != want {
		t.Errorf("SetOnHand of a product never counted = %+v, %v, want %+v", got, err, want)
	}
}
