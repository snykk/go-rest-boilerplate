package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderDelivered tells the order's customer that it was delivered.
func (h *Handler) orderDelivered(ctx context.Context, event outbox.Event) error {
	var order contract.OrderDelivered
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderDelivered)
	}

	productIDs := make([]string, len(order.Lines))
	for i, line := range order.Lines {
		productIDs[i] = line.ProductID
	}
	return h.useCases.SendOrderDelivery(ctx, usecase.OrderDelivered{
		ID:         event.ID,
		OrderID:    order.OrderID,
		AccountID:  order.AccountID,
		ProductIDs: productIDs,
	})
}
