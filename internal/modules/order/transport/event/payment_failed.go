package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// paymentFailed records the failed payment on its order.
func (h *Handler) paymentFailed(ctx context.Context, event outbox.Event) error {
	var payment contract.PaymentFailed
	if err := json.Unmarshal(event.Payload, &payment); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypePaymentFailed)
	}
	return h.useCases.RecordPaymentFailure(ctx, usecase.PaymentEvent{
		ID:        event.ID,
		OrderID:   payment.OrderID,
		PaymentID: payment.PaymentID,
	}, payment.Reason)
}
