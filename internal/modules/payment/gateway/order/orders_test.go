package order_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/order"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// Due says what an order costs, and why it cannot be paid in the module's own terms.
func TestOrdersDue(t *testing.T) {
	errDown := errors.New("order down")
	tCases := []struct {
		name    string
		payable contract.Payable
		err     error
		want    usecase.Due
		wantErr error
	}{
		{
			name:    "an order to pay",
			payable: contract.Payable{Total: 2250, Currency: "USD"},
			want:    usecase.Due{Amount: 2250, Currency: "USD"},
		},
		{name: "an order the account does not have", err: contract.ErrNotFound, wantErr: domain.ErrOrderNotFound},
		{name: "an order that cannot be paid", err: contract.ErrNotPayable, wantErr: domain.ErrOrderNotPayable},
		{name: "a failure passes through", err: errDown, wantErr: errDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			api := NewMockAPI(gomock.NewController(t))
			api.EXPECT().Payable(gomock.Any(), "account-1", "order-1").Return(tc.payable, tc.err)

			got, err := order.NewOrders(api).Due(t.Context(), "account-1", "order-1")

			if !errors.Is(err, tc.wantErr) || got != tc.want {
				t.Errorf("Due = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
