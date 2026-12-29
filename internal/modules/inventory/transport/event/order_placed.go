package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderPlaced keeps the order's units reserved for as long as the order can be paid.
func (h *Handler) orderPlaced(ctx context.Context, event outbox.Event) error {
	var order contract.OrderPlaced
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderPlaced)
	}
	return h.useCases.MarkOrdered(ctx, usecase.OrderEvent{ID: event.ID, OrderID: order.OrderID})
}
