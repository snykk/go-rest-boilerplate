package domain_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

var expiry = time.Date(2026, 12, 28, 9, 15, 0, 0, time.UTC)

// NewReservation holds the items in the order of their products, one item per product, and refuses a reservation of
// nothing.
func TestNewReservation(t *testing.T) {
	tCases := []struct {
		name    string
		items   []domain.Item
		want    []domain.Item
		wantErr error
	}{
		{
			name: "items are sorted by product and those of one product added up",
			items: []domain.Item{
				{ProductID: "b", Quantity: 1},
				{ProductID: "a", Quantity: 2},
				{ProductID: "b", Quantity: 3},
			},
			want: []domain.Item{{ProductID: "a", Quantity: 2}, {ProductID: "b", Quantity: 4}},
		},
		{name: "no item is refused", wantErr: domain.ErrInvalidReservation},
		{
			name:    "a quantity of 0 is refused",
			items:   []domain.Item{{ProductID: "a", Quantity: 1}, {ProductID: "b"}},
			wantErr: domain.ErrInvalidReservation,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.NewReservation("order-1", tc.items, expiry)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewReservation = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			want := domain.ReservationStored{
				OrderID:   "order-1",
				Items:     tc.want,
				State:     domain.StateHeld,
				ExpiresAt: expiry,
			}
			if !reflect.DeepEqual(got.Stored(), want) {
				t.Errorf("NewReservation = %+v, want %+v", got.Stored(), want)
			}
		})
	}
}

// Each method moves a reservation from the states it applies to and leaves it alone in the others, and each move
// changes the stock on hand and reserved accordingly.
func TestReservationTransitions(t *testing.T) {
	const held, ordered, committed, released, restocked = domain.StateHeld, domain.StateOrdered, domain.StateCommitted,
		domain.StateReleased, domain.StateRestocked
	markOrdered, commit, cancel, release := (*domain.Reservation).MarkOrdered, (*domain.Reservation).Commit,
		(*domain.Reservation).Cancel, (*domain.Reservation).Release
	expireAt := func(now time.Time) func(r *domain.Reservation) {
		return func(r *domain.Reservation) { r.Expire(now) }
	}
	none, freed := domain.StockChange{}, domain.StockChange{Reserved: -1}
	tCases := []struct {
		name       string
		transition func(r *domain.Reservation)
		from       domain.ReservationState
		want       domain.ReservationState
		wantStock  domain.StockChange
	}{
		{name: "placing the order keeps the stock", transition: markOrdered, from: held, want: ordered},
		{name: "a second placing changes nothing", transition: markOrdered, from: ordered, want: ordered},
		{name: "placing after the payment changes nothing", transition: markOrdered, from: committed, want: committed},
		{name: "placing after the release changes nothing", transition: markOrdered, from: released, want: released},
		{
			name:       "paying takes the units out of the store",
			transition: commit,
			from:       ordered,
			want:       committed,
			wantStock:  domain.StockChange{OnHand: -1, Reserved: -1},
		},
		{
			name:       "paying before the placing is seen does too",
			transition: commit,
			from:       held,
			want:       committed,
			wantStock:  domain.StockChange{OnHand: -1, Reserved: -1},
		},
		{
			name:       "paying after the release takes units nobody held",
			transition: commit,
			from:       released,
			want:       committed,
			wantStock:  domain.StockChange{OnHand: -1},
		},
		{name: "a second payment changes nothing", transition: commit, from: committed, want: committed},
		{name: "cancelling frees ordered units", transition: cancel, from: ordered, want: released, wantStock: freed},
		{name: "cancelling frees held units", transition: cancel, from: held, want: released, wantStock: freed},
		{name: "cancelling after the payment changes nothing", transition: cancel, from: committed, want: committed},
		{name: "releasing frees held units", transition: release, from: held, want: released, wantStock: freed},
		{name: "releasing leaves ordered units", transition: release, from: ordered, want: ordered},
		{name: "expiry frees held units", transition: expireAt(expiry), from: held, want: released, wantStock: freed},
		{
			name:       "expiry leaves units before their time",
			transition: expireAt(expiry.Add(-time.Second)),
			from:       held,
			want:       held,
		},
		{
			name:       "expiry leaves ordered units",
			transition: expireAt(expiry.Add(time.Hour)),
			from:       ordered,
			want:       ordered,
		},
		{name: "a late payment leaves restocked units", transition: commit, from: restocked, want: restocked},
		{name: "cancelling leaves restocked units", transition: cancel, from: restocked, want: restocked},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			reservation := domain.RestoreReservation(domain.ReservationStored{State: tc.from, ExpiresAt: expiry})

			tc.transition(reservation)

			if got := reservation.State(); got != tc.want {
				t.Errorf("State = %s, want %s", got, tc.want)
			}
			wantStock := tc.wantStock
			if tc.from == tc.want {
				wantStock = none
			}
			if got := domain.StockChangeBetween(tc.from, reservation.State()); got != wantStock {
				t.Errorf("StockChangeBetween = %+v, want %+v", got, wantStock)
			}
		})
	}
}

// Restock puts the units of a paid order back in the store, once. One whose payment was not seen yet is refused and
// stays as it is.
func TestReservationRestock(t *testing.T) {
	tCases := []struct {
		from      domain.ReservationState
		want      domain.ReservationState
		wantStock domain.StockChange
		wantErr   error
	}{
		{from: domain.StateCommitted, want: domain.StateRestocked, wantStock: domain.StockChange{OnHand: 1}},
		{from: domain.StateRestocked, want: domain.StateRestocked},
		{from: domain.StateHeld, want: domain.StateHeld, wantErr: domain.ErrNotCommitted},
		{from: domain.StateOrdered, want: domain.StateOrdered, wantErr: domain.ErrNotCommitted},
		{from: domain.StateReleased, want: domain.StateReleased, wantErr: domain.ErrNotCommitted},
	}

	for _, tc := range tCases {
		t.Run(string(tc.from), func(t *testing.T) {
			reservation := domain.RestoreReservation(domain.ReservationStored{State: tc.from})

			err := reservation.Restock()

			if got := reservation.State(); !errors.Is(err, tc.wantErr) || got != tc.want {
				t.Errorf("Restock = %v, %s, want %v, %s", err, got, tc.wantErr, tc.want)
			}
			if got := domain.StockChangeBetween(tc.from, reservation.State()); got != tc.wantStock {
				t.Errorf("StockChangeBetween = %+v, want %+v", got, tc.wantStock)
			}
		})
	}
}
