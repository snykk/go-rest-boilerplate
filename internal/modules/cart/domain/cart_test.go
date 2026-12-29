package domain_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/domain"
)

var (
	baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	later    = baseTime.Add(time.Minute)
)

// cartOf is a cart of the products, one unit of each, added at baseTime.
func cartOf(productIDs ...string) *domain.Cart {
	stored := domain.CartStored{AccountID: "account-1", UpdatedAt: baseTime}
	for _, productID := range productIDs {
		stored.Lines = append(stored.Lines, domain.Line{ProductID: productID, Quantity: 1, AddedAt: baseTime})
	}
	return domain.RestoreCart(stored)
}

// numbered are count different products.
func numbered(count int) []string {
	productIDs := make([]string, count)
	for i := range productIDs {
		productIDs[i] = fmt.Sprintf("product-%d", i)
	}
	return productIDs
}

// Set adds a product after the others, replaces the quantity of one the cart holds, and removes one at 0. It refuses a
// quantity past 99 and a 51st product, and leaves the cart as it was.
func TestCartSet(t *testing.T) {
	mug := domain.Line{ProductID: "mug", Quantity: 1, AddedAt: baseTime}
	bowl := domain.Line{ProductID: "bowl", Quantity: 1, AddedAt: baseTime}
	full := numbered(50)
	tCases := []struct {
		name      string
		cart      *domain.Cart
		productID string
		quantity  int
		want      []domain.Line
		wantErr   error
	}{
		{
			name:      "a new product goes last",
			cart:      cartOf("mug"),
			productID: "plate",
			quantity:  99,
			want:      []domain.Line{mug, {ProductID: "plate", Quantity: 99, AddedAt: later}},
		},
		{
			name:      "a product the cart holds keeps its place",
			cart:      cartOf("mug", "bowl"),
			productID: "mug",
			quantity:  3,
			want:      []domain.Line{{ProductID: "mug", Quantity: 3, AddedAt: baseTime}, bowl},
		},
		{name: "0 removes the product", cart: cartOf("mug", "bowl"), productID: "mug", want: []domain.Line{bowl}},
		{
			name:      "0 of a product it does not hold changes nothing",
			cart:      cartOf("mug"),
			productID: "bowl",
			want:      []domain.Line{mug},
		},
		{
			name:      "a negative quantity is refused",
			cart:      cartOf("mug"),
			productID: "mug",
			quantity:  -1,
			want:      []domain.Line{mug},
			wantErr:   domain.ErrInvalidQuantity,
		},
		{
			name:      "a quantity of 100 is refused",
			cart:      cartOf("mug"),
			productID: "mug",
			quantity:  100,
			want:      []domain.Line{mug},
			wantErr:   domain.ErrInvalidQuantity,
		},
		{
			name:      "a 51st product is refused",
			cart:      cartOf(full...),
			productID: "mug",
			quantity:  1,
			want:      cartOf(full...).Lines(),
			wantErr:   domain.ErrCartFull,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cart.Set(tc.productID, tc.quantity, later)

			if !errors.Is(err, tc.wantErr) {
				t.Errorf("Set = %v, want %v", err, tc.wantErr)
			}
			if got := tc.cart.Lines(); !slices.Equal(got, tc.want) {
				t.Errorf("Lines = %+v, want %+v", got, tc.want)
			}
			if touched := tc.cart.Stored().UpdatedAt.Equal(later); touched != (tc.wantErr == nil) {
				t.Errorf("cart touched = %t, want %t", touched, tc.wantErr == nil)
			}
		})
	}
}

// A full cart still takes another quantity of a product it holds.
func TestCartSetWhenFull(t *testing.T) {
	cart := cartOf(numbered(50)...)

	if err := cart.Set("product-7", 5, later); err != nil {
		t.Errorf("Set = %v, want nil", err)
	}
}

// Take leaves what was added after the order, and removes a product with no unit left.
func TestCartTake(t *testing.T) {
	tCases := []struct {
		name      string
		productID string
		quantity  int
		want      []domain.Line
	}{
		{
			name:      "the units that were not ordered stay",
			productID: "mug",
			quantity:  2,
			want:      []domain.Line{{ProductID: "mug", Quantity: 1, AddedAt: baseTime}},
		},
		{name: "a product ordered whole goes", productID: "mug", quantity: 3},
		{name: "a product reduced since the order goes", productID: "mug", quantity: 5},
		{
			name:      "a product removed since the order changes nothing",
			productID: "bowl",
			quantity:  1,
			want:      []domain.Line{{ProductID: "mug", Quantity: 3, AddedAt: baseTime}},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			cart := cartOf("mug")
			if err := cart.Set("mug", 3, baseTime); err != nil {
				t.Fatalf("Set = %v, want nil", err)
			}

			cart.Take(tc.productID, tc.quantity, later)

			if got := cart.Lines(); !slices.Equal(got, tc.want) {
				t.Errorf("Lines = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// Clear empties the cart.
func TestCartClear(t *testing.T) {
	cart := cartOf("mug", "bowl")

	cart.Clear(later)

	want := domain.CartStored{AccountID: "account-1", UpdatedAt: later}
	if got := cart.Stored(); got.AccountID != want.AccountID || len(got.Lines) != 0 || got.UpdatedAt != want.UpdatedAt {
		t.Errorf("Stored = %+v, want %+v", got, want)
	}
}
