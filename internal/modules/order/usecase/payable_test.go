package usecase_test

import (
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// Payable tells what the account's order costs while it is pending and its time is not over.
func TestPayable(t *testing.T) {
	inTime := baseTime.Add(time.Second)
	tCases := []struct {
		name    string
		account string
		order   *domain.Order
		err     error
		want    contract.Payable
		wantErr error
	}{
		{
			name:    "a pending order",
			account: accountID,
			order:   orderIn(domain.StatePending, inTime),
			want:    contract.Payable{Total: 5000, Currency: "USD"},
		},
		{
			name:    "an order whose time is over",
			account: accountID,
			order:   orderIn(domain.StatePending, baseTime),
			wantErr: contract.ErrNotPayable,
		},
		{
			name:    "a cancelled order",
			account: accountID,
			order:   orderIn(domain.StateCancelled, inTime),
			wantErr: contract.ErrNotPayable,
		},
		{
			name:    "another account's order",
			account: "account-2",
			order:   orderIn(domain.StatePending, inTime),
			wantErr: domain.ErrOrderNotFound,
		},
		{name: "a store failure", account: accountID, err: errStoreDown, wantErr: errStoreDown},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.orders.EXPECT().ByID(gomock.Any(), orderID).Return(tc.order, tc.err)

			got, err := f.useCase.Payable(t.Context(), tc.account, orderID)

			if !errors.Is(err, tc.wantErr) || got != tc.want {
				t.Errorf("Payable = %+v, %v, want %+v, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
