package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// Payable returns what the account's order costs while it can be paid. It returns domain.ErrOrderNotFound for an
// unknown ID and for the order of another account, contract.ErrNotPayable for an order that is no longer pending or has
// expired, and the store's error when it fails.
func (u *OrderUsecase) Payable(ctx context.Context, accountID, orderID string) (contract.Payable, error) {
	order, err := u.deps.Orders.ByID(ctx, orderID)
	if err != nil {
		return contract.Payable{}, err
	}
	if !order.OwnedBy(accountID) {
		return contract.Payable{}, domain.ErrOrderNotFound
	}
	if !order.PayableAt(u.deps.Clock.Now()) {
		return contract.Payable{}, contract.ErrNotPayable
	}
	stored := order.Stored()
	return contract.Payable{Total: stored.Total, Currency: stored.Currency}, nil
}
