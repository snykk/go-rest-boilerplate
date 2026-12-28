package inventory_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
)

// Reserve hands the items on in the module's own terms, Release the order, and both return what the use cases do.
func TestAPI(t *testing.T) {
	expiresAt := time.Date(2026, 12, 28, 9, 15, 0, 0, time.UTC)
	short := &contract.OutOfStockError{ProductIDs: []string{"product-1"}}
	reserver := NewMockReserver(gomock.NewController(t))
	reserver.EXPECT().
		Reserve(gomock.Any(), "order-1", []domain.Item{{ProductID: "product-1", Quantity: 2}}, expiresAt).
		Return(short)
	reserver.EXPECT().Release(gomock.Any(), "order-1").Return(nil)
	api := inventory.NewAPI(reserver)

	err := api.Reserve(t.Context(), "order-1", []contract.Item{{ProductID: "product-1", Quantity: 2}}, expiresAt)
	if !errors.Is(err, short) {
		t.Errorf("Reserve = %v, want %v", err, short)
	}
	if want := "out of stock: product-1"; err.Error() != want {
		t.Errorf("Reserve = %q, want %q", err, want)
	}
	if err := api.Release(t.Context(), "order-1"); err != nil {
		t.Errorf("Release = %v, want nil", err)
	}
}
