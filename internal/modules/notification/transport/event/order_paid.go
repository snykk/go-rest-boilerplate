package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderPaid confirms the order to its customer.
func (h *Handler) orderPaid(ctx context.Context, event outbox.Event) error {
	var order contract.OrderPaid
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderPaid)
	}

	lines := make([]usecase.OrderedLine, len(order.Lines))
	for i, line := range order.Lines {
		lines[i] = usecase.OrderedLine(line)
	}
	return h.useCases.SendOrderConfirmation(ctx, usecase.OrderPaid{
		ID:        event.ID,
		OrderID:   order.OrderID,
		AccountID: order.AccountID,
		Lines:     lines,
		Subtotal:  order.Subtotal,
		Discount:  order.Discount,
		Total:     order.Total,
		Currency:  order.Currency,
	})
}
