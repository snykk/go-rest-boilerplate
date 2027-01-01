package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
)

// ListInput asks for a page of orders.
type ListInput struct {
	// State is that of the orders; empty means any.
	State domain.State
	// Limit is the page size: 0 or less means the default, and more than the maximum the maximum.
	Limit int
	// Offset is how many orders to skip; less than 0 means 0.
	Offset int
}

// OrderPage is one page of orders with the number of all and the page bounds that were used.
type OrderPage struct {
	Items  []OrderView
	Total  int
	Limit  int
	Offset int
}

// ListOrders returns the page of orders the input asks for, newest first, among those the caller may see: a customer's
// own, everyone's for staff. It returns the store's error when it fails.
func (u *OrderUsecase) ListOrders(ctx context.Context, caller Caller, input ListInput) (OrderPage, error) {
	limit := input.Limit
	if limit <= 0 {
		limit = u.deps.PageSize.Default
	}
	query := OrderQuery{
		AccountID: caller.AccountID,
		State:     input.State,
		Limit:     min(limit, u.deps.PageSize.Max),
		Offset:    max(input.Offset, 0),
	}
	if caller.Staff {
		query.AccountID = ""
	}

	orders, total, err := u.deps.Orders.List(ctx, query)
	if err != nil {
		return OrderPage{}, err
	}
	page := OrderPage{Items: make([]OrderView, len(orders)), Total: total, Limit: query.Limit, Offset: query.Offset}
	for i := range orders {
		page.Items[i] = viewOf(&orders[i])
	}
	return page, nil
}
