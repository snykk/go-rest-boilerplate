package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderRefunded puts the order's units back in the store.
func (h *Handler) orderRefunded(ctx context.Context, event outbox.Event) error {
	var order contract.OrderRefunded
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderRefunded)
	}
	return h.useCases.Restock(ctx, usecase.OrderEvent{ID: event.ID, OrderID: order.OrderID})
}
