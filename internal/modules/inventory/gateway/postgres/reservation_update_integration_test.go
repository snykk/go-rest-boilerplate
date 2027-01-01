//go:build integration

package postgres_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// Update saves a change of state with what it does to the stock, and nothing when the change is refused or the state
// stays, and returns the stock it changed. A payment after the release takes units nobody held, below 0 when none are
// left, and a refund puts them back.
func TestReservationRepoUpdate(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewReservationRepo(pool)
	productID := countProduct(t, pool, 2)
	reservation := newReservation(t, domain.Item{ProductID: productID, Quantity: 2})
	orderID := reservation.Stored().OrderID
	if err := repo.Create(t.Context(), reservation); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}
	errRefused := errors.New("refused")
	always := func(change func(r *domain.Reservation)) func(r *domain.Reservation) error {
		return func(r *domain.Reservation) error {
			change(r)
			return nil
		}
	}

	steps := []struct {
		name         string
		change       func(r *domain.Reservation) error
		wantErr      error
		wantOnHand   int
		wantReserved int
	}{
		{name: "placed", change: always((*domain.Reservation).MarkOrdered), wantOnHand: 2, wantReserved: 2},
		{
			name: "refused",
			change: func(r *domain.Reservation) error {
				r.Cancel()
				return errRefused
			},
			wantErr:      errRefused,
			wantOnHand:   2,
			wantReserved: 2,
		},
		{name: "cancelled", change: always((*domain.Reservation).Cancel), wantOnHand: 2},
		{name: "cancelled again", change: always((*domain.Reservation).Cancel), wantOnHand: 2},
		{name: "paid after the release", change: always((*domain.Reservation).Commit)},
		{name: "paid again", change: always((*domain.Reservation).Commit)},
		{name: "refunded", change: (*domain.Reservation).Restock, wantOnHand: 2},
		{name: "refunded again", change: (*domain.Reservation).Restock, wantOnHand: 2},
	}
	stock := domain.Stock{ProductID: productID, OnHand: 2, Reserved: 2}
	for _, step := range steps {
		after := domain.Stock{ProductID: productID, OnHand: step.wantOnHand, Reserved: step.wantReserved}
		var want []domain.StockUpdate
		if after != stock {
			want = []domain.StockUpdate{{Before: stock, After: after}}
		}

		updates, err := repo.Update(t.Context(), orderID, step.change)

		if !slices.Equal(updates, want) || !errors.Is(err, step.wantErr) {
			t.Errorf("%s: Update = %+v, %v, want %+v, %v", step.name, updates, err, want, step.wantErr)
		}
		wantStock(t, pool, productID, step.wantOnHand, step.wantReserved)
		stock = after
	}

	_, err := repo.Update(t.Context(), id.New(), always((*domain.Reservation).Cancel))
	if !errors.Is(err, domain.ErrReservationNotFound) {
		t.Errorf("Update of an unknown order = %v, want %v", err, domain.ErrReservationNotFound)
	}
}
