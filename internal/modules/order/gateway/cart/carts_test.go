package cart_test

import (
	"errors"
	"slices"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/cart"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// Items hands on what the cart holds, and the cart module's error.
func TestCartsItems(t *testing.T) {
	errDown := errors.New("cart down")
	tCases := []struct {
		name    string
		held    []contract.Item
		err     error
		want    []usecase.Item
		wantErr error
	}{
		{
			name: "the items keep their order",
			held: []contract.Item{{ProductID: "mug", Quantity: 2}, {ProductID: "bowl", Quantity: 1}},
			want: []usecase.Item{{ProductID: "mug", Quantity: 2}, {ProductID: "bowl", Quantity: 1}},
		},
		{name: "a failure passes through", err: errDown, wantErr: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().Items(gomock.Any(), "account-1").Return(tc.held, tc.err)

			got, err := cart.NewCarts(api).Items(t.Context(), "account-1")

			if !slices.Equal(got, tc.want) || !errors.Is(err, tc.wantErr) {
				t.Errorf("Items = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
