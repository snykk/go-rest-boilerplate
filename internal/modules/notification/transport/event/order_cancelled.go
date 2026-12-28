package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// reasons are the order module's reasons in the module's own terms. Any other is domain.ReasonUnknown.
var reasons = map[string]domain.Reason{
	contract.ReasonExpired:  domain.ReasonNotPaid,
	contract.ReasonCustomer: domain.ReasonCustomer,
	contract.ReasonStaff:    domain.ReasonStaff,
}

// orderCancelled tells the order's customer that it was cancelled.
func (h *Handler) orderCancelled(ctx context.Context, event outbox.Event) error {
	var order contract.OrderCancelled
	if err := json.Unmarshal(event.Payload, &order); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeOrderCancelled)
	}
	return h.useCases.SendOrderCancellation(ctx, usecase.OrderCancelled{
		ID:        event.ID,
		OrderID:   order.OrderID,
		AccountID: order.AccountID,
		Reason:    reasons[order.Reason],
	})
}
