package domain_test

import (
	"errors"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Available is what is on hand and not reserved, never below 0.
func TestStockAvailable(t *testing.T) {
	tCases := []struct {
		name  string
		stock domain.Stock
		want  int
	}{
		{name: "reserved units are not available", stock: domain.Stock{OnHand: 5, Reserved: 2}, want: 3},
		{name: "a count under the reserved units leaves none", stock: domain.Stock{OnHand: 1, Reserved: 2}},
		{name: "no count leaves none"},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.stock.Available(); got != tc.want {
				t.Errorf("Available = %d, want %d", got, tc.want)
			}
		})
	}
}

// BecameAvailable is true only for a change from no available unit to some, whatever is on hand or reserved.
func TestStockUpdateBecameAvailable(t *testing.T) {
	tCases := []struct {
		name   string
		before domain.Stock
		after  domain.Stock
		want   bool
	}{
		{name: "the first unit", after: domain.Stock{OnHand: 1}, want: true},
		{name: "one more unit", before: domain.Stock{OnHand: 1}, after: domain.Stock{OnHand: 2}},
		{name: "the last unit gone", before: domain.Stock{OnHand: 1}, after: domain.Stock{}},
		{
			name:   "a reserved unit given back",
			before: domain.Stock{OnHand: 2, Reserved: 2},
			after:  domain.Stock{OnHand: 2, Reserved: 1},
			want:   true,
		},
		{
			name:   "an oversold product that is still short",
			before: domain.Stock{OnHand: 1, Reserved: 3},
			after:  domain.Stock{OnHand: 1, Reserved: 1},
		},
		{
			name:   "an oversold product with a unit left over",
			before: domain.Stock{OnHand: 1, Reserved: 3},
			after:  domain.Stock{OnHand: 1},
			want:   true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			update := domain.StockUpdate{Before: tc.before, After: tc.after}
			if got := update.BecameAvailable(); got != tc.want {
				t.Errorf("BecameAvailable of %+v = %t, want %t", update, got, tc.want)
			}
		})
	}
}

// CheckOnHand takes a count from 0 to 1,000,000.
func TestCheckOnHand(t *testing.T) {
	tCases := []struct {
		name    string
		onHand  int
		wantErr error
	}{
		{name: "none", onHand: 0},
		{name: "the most", onHand: 1_000_000},
		{name: "fewer than none", onHand: -1, wantErr: domain.ErrInvalidOnHand},
		{name: "more than the most", onHand: 1_000_001, wantErr: domain.ErrInvalidOnHand},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := domain.CheckOnHand(tc.onHand); !errors.Is(err, tc.wantErr) {
				t.Errorf("CheckOnHand(%d) = %v, want %v", tc.onHand, err, tc.wantErr)
			}
		})
	}
}
