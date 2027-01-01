//go:build integration

package postgres_test

import (
	"log/slog"
	"sync"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Orders that hold every unit of a product and are cancelled at the same moment announce it as available once.
func TestCancelTogether(t *testing.T) {
	const orders = 20
	pool := newPool(t)
	repo := postgres.NewReservationRepo(pool)
	useCase := usecase.NewReservationUsecase(usecase.ReservationDeps{
		Reservations: repo,
		Unit:         postgres.NewUnitOfWork(pool),
		Clock:        clock.Real{},
		IDs:          id.Generator{},
		Log:          slog.New(slog.DiscardHandler),
	})
	productID := countProduct(t, pool, orders)
	var cancelled [orders]usecase.OrderEvent
	for i := range cancelled {
		reservation := newReservation(t, one(productID))
		if err := repo.Create(t.Context(), reservation); err != nil {
			t.Fatalf("Create = %v, want nil", err)
		}
		cancelled[i] = usecase.OrderEvent{ID: id.New(), OrderID: reservation.Stored().OrderID}
	}

	var cancelling sync.WaitGroup
	for _, event := range cancelled {
		cancelling.Go(func() {
			if err := useCase.Cancel(t.Context(), event); err != nil {
				t.Errorf("Cancel = %v, want nil", err)
			}
		})
	}
	cancelling.Wait()

	wantStock(t, pool, productID, orders, 0)
	if got := announced(t, pool); len(got) != 1 || got[0].ProductID != productID || got[0].Available != 1 {
		t.Errorf("events = %+v, want one of the product with 1 available", got)
	}
}
