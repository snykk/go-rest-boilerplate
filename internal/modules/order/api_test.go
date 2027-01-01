package order_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// Payable returns what the use case does, with the contract's error for an order the account does not have.
func TestAPIPayable(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	tCases := []struct {
		name    string
		payable contract.Payable
		err     error
		want    error
	}{
		{name: "an order to pay", payable: contract.Payable{Total: 2250, Currency: "USD"}},
		{name: "an order the account does not have", err: domain.ErrOrderNotFound, want: contract.ErrNotFound},
		{name: "an order that cannot be paid", err: contract.ErrNotPayable, want: contract.ErrNotPayable},
		{name: "a store failure", err: errStoreDown, want: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			orders := NewMockOrderReader(gomock.NewController(t))
			orders.EXPECT().Payable(gomock.Any(), "account-1", "order-1").Return(tc.payable, tc.err)

			got, err := order.NewAPI(orders).Payable(t.Context(), "account-1", "order-1")

			if !errors.Is(err, tc.want) || got != tc.payable {
				t.Errorf("Payable = %+v, %v, want %+v, %v", got, err, tc.payable, tc.want)
			}
		})
	}
}

// HasDelivered returns what the use case does.
func TestAPIHasDelivered(t *testing.T) {
	errStoreDown := errors.New("dial tcp: connection refused")
	for _, tc := range []struct {
		name string
		want bool
		err  error
	}{
		{name: "a product that was delivered", want: true},
		{name: "one that was not"},
		{name: "a store failure", err: errStoreDown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orders := NewMockOrderReader(gomock.NewController(t))
			orders.EXPECT().HasDelivered(gomock.Any(), "account-1", "mug").Return(tc.want, tc.err)

			got, err := order.NewAPI(orders).HasDelivered(t.Context(), "account-1", "mug")

			if got != tc.want || !errors.Is(err, tc.err) {
				t.Errorf("HasDelivered = %t, %v, want %t, %v", got, err, tc.want, tc.err)
			}
		})
	}
}
