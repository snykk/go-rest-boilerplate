package cart_test

import (
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
)

// Items returns the items of the account's cart.
func TestAPIItems(t *testing.T) {
	want := []contract.Item{{ProductID: "product-1", Quantity: 2}}
	carts := NewMockItemReader(gomock.NewController(t))
	carts.EXPECT().Items(gomock.Any(), "account-1").Return(want, nil)

	if got, err := cart.NewAPI(carts).Items(t.Context(), "account-1"); err != nil || !slices.Equal(got, want) {
		t.Errorf("Items = %+v, %v, want %+v", got, err, want)
	}
}
