package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderRefunded tells the order's customer that their money went back.
func (h *Handler) orderRefunded(ctx context.Context, event outbox.Event) error {
	var order contract.OrderRefunded
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderRefunded)
	}
	return h.useCases.SendOrderRefund(ctx, usecase.OrderRefunded{
		ID:        event.ID,
		OrderID:   order.OrderID,
		AccountID: order.AccountID,
		Amount:    order.Amount,
		Currency:  order.Currency,
	})
}
