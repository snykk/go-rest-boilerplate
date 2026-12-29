//go:build integration

package postgres_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Create reserves every item or none, names each product that lacks stock, and changes nothing for an order that has a
// reservation already.
func TestReservationRepoCreate(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewReservationRepo(pool)
	plenty, scarce, uncounted := countProduct(t, pool, 5), countProduct(t, pool, 1), id.New()
	enough := newReservation(t, domain.Item{ProductID: plenty, Quantity: 2}, one(scarce))

	for range 2 {
		if err := repo.Create(t.Context(), enough); err != nil {
			t.Fatalf("Create = %v, want nil", err)
		}
		wantStock(t, pool, plenty, 5, 2)
		wantStock(t, pool, scarce, 1, 1)
	}

	err := repo.Create(t.Context(), newReservation(t, one(plenty), one(scarce), one(uncounted)))
	short, ok := errors.AsType[*contract.OutOfStockError](err)
	want := []string{scarce, uncounted}
	slices.Sort(want)
	if !ok || !slices.Equal(short.ProductIDs, want) || errstack.Frames(err) != nil {
		t.Errorf("Create past the stock = %v with stack %v, want %v without one", err, errstack.Frames(err), want)
	}
	wantStock(t, pool, plenty, 5, 2)
	wantStock(t, pool, scarce, 1, 1)
}

// Of the orders that reserve the last unit at the same time, exactly one gets it.
func TestReservationRepoCreateConcurrently(t *testing.T) {
	const orders = 20
	pool := newPool(t)
	repo := postgres.NewReservationRepo(pool)
	last := countProduct(t, pool, 1)
	reservations := make([]*domain.Reservation, orders)
	for i := range reservations {
		reservations[i] = newReservation(t, one(last))
	}

	failures := make([]error, orders)
	var reserving sync.WaitGroup
	for i, reservation := range reservations {
		reserving.Go(func() { failures[i] = repo.Create(t.Context(), reservation) })
	}
	reserving.Wait()

	refused := 0
	for _, err := range failures {
		if err == nil {
			continue
		}
		refused++
		if _, ok := errors.AsType[*contract.OutOfStockError](err); !ok {
			t.Errorf("Create = %v, want an OutOfStockError", err)
		}
	}
	if refused != orders-1 {
		t.Errorf("refused reservations = %d, want %d", refused, orders-1)
	}
	wantStock(t, pool, last, 1, 1)
}

// Orders that reserve the same products, named in opposite orders, all finish.
func TestReservationRepoCreateCrossed(t *testing.T) {
	const orders = 20
	pool := newPool(t)
	repo := postgres.NewReservationRepo(pool)
	first, second := countProduct(t, pool, orders), countProduct(t, pool, orders)
	reservations := make([]*domain.Reservation, orders)
	for i := range reservations {
		reservations[i] = newReservation(t, one(first), one(second))
		if i%2 == 1 {
			reservations[i] = newReservation(t, one(second), one(first))
		}
	}

	failures := make([]error, orders)
	var reserving sync.WaitGroup
	for i, reservation := range reservations {
		reserving.Go(func() { failures[i] = repo.Create(t.Context(), reservation) })
	}
	reserving.Wait()

	if err := errors.Join(failures...); err != nil {
		t.Errorf("Create = %v, want nil", err)
	}
	wantStock(t, pool, first, orders, orders)
	wantStock(t, pool, second, orders, orders)
}
