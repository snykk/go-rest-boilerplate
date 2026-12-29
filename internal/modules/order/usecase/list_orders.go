package usecase

import "context"

// OrderPage is one page of orders with the number of all and the page bounds that were used.
type OrderPage struct {
	Items  []OrderView
	Total  int
	Limit  int
	Offset int
}

// ListOrders returns a page of the orders the caller may see, newest first: a customer's own, everyone's for staff. A
// limit of 0 or less means the default page size, one over its maximum the maximum, and a negative offset 0. It returns
// the store's error when it fails.
func (u *OrderUsecase) ListOrders(ctx context.Context, caller Caller, limit, offset int) (OrderPage, error) {
	if limit <= 0 {
		limit = u.deps.PageSize.Default
	}
	limit, offset = min(limit, u.deps.PageSize.Max), max(offset, 0)
	accountID := caller.AccountID
	if caller.Staff {
		accountID = ""
	}

	orders, total, err := u.deps.Orders.List(ctx, accountID, limit, offset)
	if err != nil {
		return OrderPage{}, err
	}
	page := OrderPage{Items: make([]OrderView, len(orders)), Total: total, Limit: limit, Offset: offset}
	for i := range orders {
		page.Items[i] = viewOf(&orders[i])
	}
	return page, nil
}
