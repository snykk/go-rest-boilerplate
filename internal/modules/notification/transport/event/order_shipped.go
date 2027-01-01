package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderShipped tells the order's customer that it is on its way.
func (h *Handler) orderShipped(ctx context.Context, event outbox.Event) error {
	var order contract.OrderShipped
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderShipped)
	}
	return h.useCases.SendOrderShipment(ctx, usecase.OrderShipped{
		ID:        event.ID,
		OrderID:   order.OrderID,
		AccountID: order.AccountID,
		Tracking:  order.Tracking,
	})
}
