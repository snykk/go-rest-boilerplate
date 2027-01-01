package event

import (
	"context"
	"encoding/json"
	"errors"

	ordercontract "github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// refundRequested refunds the payment the order names.
func (h *Handler) refundRequested(ctx context.Context, event outbox.Event) error {
	input, err := refundInputOf(event)
	if err != nil {
		return err
	}
	_, err = h.useCases.RefundPayment(ctx, input)
	return err
}

// refundGivenUp fails the refund of the payment the order names.
func (h *Handler) refundGivenUp(ctx context.Context, event outbox.Event, cause error) error {
	input, err := refundInputOf(event)
	if err != nil {
		return nil //nolint:nilerr // a payload nobody can read names no refund to fail
	}
	_, err = h.useCases.FailRefund(ctx, input, failureReasonOf(cause))
	return err
}

func refundInputOf(event outbox.Event) (usecase.RefundInput, error) {
	var requested ordercontract.OrderRefundRequested
	if err := json.Unmarshal(event.Payload, &requested); err != nil {
		return usecase.RefundInput{}, errstack.Wrap(err, "decode "+ordercontract.TypeOrderRefundRequested)
	}
	return usecase.RefundInput{
		PaymentID: requested.PaymentID,
		Amount:    requested.Amount,
		Reason:    requested.Reason,
	}, nil
}

// failureReasonOf returns the contract's reason for a refund given up because of cause.
func failureReasonOf(cause error) string {
	switch {
	case errors.Is(cause, domain.ErrProviderUnavailable):
		return contract.FailureProviderUnavailable
	case errors.Is(cause, domain.ErrRefundRefused), errors.Is(cause, domain.ErrNotRefundable):
		return contract.FailureRefused
	default:
		return contract.FailureError
	}
}
