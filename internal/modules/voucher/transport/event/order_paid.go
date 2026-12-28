package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderPaid uses up the order's voucher.
func (h *Handler) orderPaid(ctx context.Context, event outbox.Event) error {
	var order contract.OrderPaid
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderPaid)
	}
	_, err := h.useCases.Redeem(ctx, usecase.OrderEvent{ID: event.ID, OrderID: order.OrderID})
	return err
}
