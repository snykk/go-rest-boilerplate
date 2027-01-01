package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderRefunded counts what went back to the customer.
func (h *Handler) orderRefunded(ctx context.Context, event outbox.Event) error {
	var order contract.OrderRefunded
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderRefunded)
	}
	return h.useCases.RecordRefund(ctx, usecase.Entry{
		EventID:  event.ID,
		At:       order.At,
		Amount:   order.Amount,
		Currency: order.Currency,
	})
}
