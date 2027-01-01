package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// refundSucceeded records on the order that the money of its payment went back.
func (h *Handler) refundSucceeded(ctx context.Context, event outbox.Event) error {
	var refund contract.RefundSucceeded
	if err := json.Unmarshal(event.Payload, &refund); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypeRefundSucceeded)
	}
	return h.useCases.RecordRefund(ctx, usecase.PaymentEvent{
		ID:        event.ID,
		OrderID:   refund.OrderID,
		PaymentID: refund.PaymentID,
		Amount:    refund.Amount,
	})
}
