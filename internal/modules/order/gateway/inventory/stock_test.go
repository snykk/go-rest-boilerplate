package inventory_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/gateway/inventory"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// Reserve asks for the items of the order, and names the products that lack stock in the module's own terms.
func TestStockReserve(t *testing.T) {
	expiresAt := time.Date(2026, 12, 28, 9, 15, 0, 0, time.UTC)
	errDown := errors.New("inventory down")
	tCases := []struct {
		name string
		err  error
		want error
	}{
		{name: "the items are reserved"},
		{
			name: "the products that lack stock are named",
			err:  &contract.OutOfStockError{ProductIDs: []string{"mug"}},
			want: &domain.OutOfStockError{ProductIDs: []string{"mug"}},
		},
		{name: "a failure passes through", err: errDown, want: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().
				Reserve(gomock.Any(), "order-1", []contract.Item{{ProductID: "mug", Quantity: 2}}, expiresAt).
				Return(tc.err)

			items := []usecase.Item{{ProductID: "mug", Quantity: 2}}
			err := inventory.NewStock(api).Reserve(t.Context(), "order-1", items, expiresAt)

			if !reflect.DeepEqual(err, tc.want) {
				t.Errorf("Reserve = %v, want %v", err, tc.want)
			}
		})
	}
}

// Release gives the order's units back.
func TestStockRelease(t *testing.T) {
	errDown := errors.New("inventory down")
	api := NewMockAPI(gomock.NewController(t))
	api.EXPECT().Release(gomock.Any(), "order-1").Return(errDown)

	if err := inventory.NewStock(api).Release(t.Context(), "order-1"); !errors.Is(err, errDown) {
		t.Errorf("Release = %v, want %v", err, errDown)
	}
}
