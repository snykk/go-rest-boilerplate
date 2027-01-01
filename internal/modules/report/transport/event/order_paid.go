package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// orderPaid counts the order as a sale.
func (h *Handler) orderPaid(ctx context.Context, event outbox.Event) error {
	var order contract.OrderPaid
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderPaid)
	}
	return h.useCases.RecordSale(ctx, usecase.Entry{
		EventID:  event.ID,
		At:       order.At,
		Amount:   order.Total,
		Currency: order.Currency,
	})
}
