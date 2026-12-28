package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderCancelled gives the order's use of its voucher back.
func (h *Handler) orderCancelled(ctx context.Context, event outbox.Event) error {
	var order contract.OrderCancelled
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderCancelled)
	}
	return h.useCases.Cancel(ctx, usecase.OrderEvent{ID: event.ID, OrderID: order.OrderID})
}
