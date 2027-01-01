package payment

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// metered is the payment use cases with their business metrics: payments_total counts the payments settled, and
// refunds_total the refunds made or given up, each by result, succeeded or failed.
type metered struct {
	*usecase.PaymentUsecase
	payments metric.Int64Counter
	refunds  metric.Int64Counter
}

func newMetered(next *usecase.PaymentUsecase, meterProvider metric.MeterProvider) *metered {
	meter := meterProvider.Meter("payment")
	counter := func(name, description, unit string) metric.Int64Counter {
		created, err := meter.Int64Counter(name, metric.WithDescription(description), metric.WithUnit(unit))
		if err != nil {
			otel.Handle(err)
		}
		return created
	}
	return &metered{
		PaymentUsecase: next,
		payments:       counter("payments_total", "Payments the provider settled.", "{payment}"),
		refunds:        counter("refunds_total", "Refunds made or given up.", "{refund}"),
	}
}

// SettlePayment counts the payment it settles.
func (m *metered) SettlePayment(ctx context.Context, settlement usecase.Settlement) (bool, error) {
	settled, err := m.PaymentUsecase.SettlePayment(ctx, settlement)
	switch {
	case settled && settlement.Paid:
		m.countSettled(ctx, domain.StateSucceeded, 1)
	case settled:
		m.countSettled(ctx, domain.StateFailed, 1)
	}
	return settled, err
}

// ReconcilePayments counts the payments it settles.
func (m *metered) ReconcilePayments(ctx context.Context) (usecase.Reconciled, error) {
	reconciled, err := m.PaymentUsecase.ReconcilePayments(ctx)
	m.countSettled(ctx, domain.StateSucceeded, reconciled.Succeeded)
	m.countSettled(ctx, domain.StateFailed, reconciled.Failed)
	return reconciled, err
}

// RefundPayment counts the refund it makes.
func (m *metered) RefundPayment(ctx context.Context, input usecase.RefundInput) (bool, error) {
	refunded, err := m.PaymentUsecase.RefundPayment(ctx, input)
	if refunded {
		m.countRefund(ctx, domain.RefundSucceeded)
	}
	return refunded, err
}

// FailRefund counts the refund it gives up.
func (m *metered) FailRefund(ctx context.Context, input usecase.RefundInput, failureReason string) (bool, error) {
	failed, err := m.PaymentUsecase.FailRefund(ctx, input, failureReason)
	if failed {
		m.countRefund(ctx, domain.RefundFailed)
	}
	return failed, err
}

func (m *metered) countRefund(ctx context.Context, result domain.RefundState) {
	m.refunds.Add(ctx, 1, metric.WithAttributes(attribute.String("result", string(result))))
}

func (m *metered) countSettled(ctx context.Context, result domain.State, count int) {
	if count > 0 {
		m.payments.Add(ctx, int64(count), metric.WithAttributes(attribute.String("result", string(result))))
	}
}
