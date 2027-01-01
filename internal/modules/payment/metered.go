package payment

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// metered is the payment use cases with their business metric: payments_total counts the payments settled, by result,
// succeeded or failed.
type metered struct {
	*usecase.PaymentUsecase
	payments metric.Int64Counter
}

func newMetered(next *usecase.PaymentUsecase, meterProvider metric.MeterProvider) *metered {
	payments, err := meterProvider.Meter("payment").Int64Counter("payments_total",
		metric.WithDescription("Payments the provider settled."), metric.WithUnit("{payment}"))
	if err != nil {
		otel.Handle(err)
	}
	return &metered{PaymentUsecase: next, payments: payments}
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

func (m *metered) countSettled(ctx context.Context, result domain.State, count int) {
	if count > 0 {
		m.payments.Add(ctx, int64(count), metric.WithAttributes(attribute.String("result", string(result))))
	}
}
