package event

import (
	"context"
	"encoding/json"

	cartcontract "github.com/snykk/go-rest-boilerplate/internal/modules/cart/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderPlaced takes the order's units out of the cart of its account.
func (h *Handler) orderPlaced(ctx context.Context, event outbox.Event) error {
	var order contract.OrderPlaced
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderPlaced)
	}

	items := make([]cartcontract.Item, len(order.Lines))
	for i, line := range order.Lines {
		items[i] = cartcontract.Item{ProductID: line.ProductID, Quantity: line.Quantity}
	}
	return h.useCases.RemoveOrdered(ctx, usecase.OrderPlaced{ID: event.ID, AccountID: order.AccountID, Items: items})
}
