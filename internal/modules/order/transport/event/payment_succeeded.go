package event

import (
	"context"
	"encoding/json"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// paymentSucceeded makes the payment's order paid.
func (h *Handler) paymentSucceeded(ctx context.Context, event outbox.Event) error {
	var payment contract.PaymentSucceeded
	if err := json.Unmarshal(event.Payload, &payment); err != nil {
		return errstack.Wrap(err, "decode "+contract.TypePaymentSucceeded)
	}
	_, _, err := h.useCases.MarkPaid(ctx, usecase.PaymentEvent{
		ID:        event.ID,
		OrderID:   payment.OrderID,
		PaymentID: payment.PaymentID,
		Amount:    payment.Amount,
	})
	return err
}
