package voucher

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// metered is the hold use cases with their business metric: voucher_overused_total counts the paid orders whose voucher
// had been released.
type metered struct {
	*usecase.HoldUsecase
	overused metric.Int64Counter
}

func newMetered(next *usecase.HoldUsecase, meterProvider metric.MeterProvider) *metered {
	overused, err := meterProvider.Meter("voucher").Int64Counter("voucher_overused_total",
		metric.WithDescription("Paid orders whose voucher had been released."),
		metric.WithUnit("{order}"))
	if err != nil {
		otel.Handle(err)
	}
	return &metered{HoldUsecase: next, overused: overused}
}

// Redeem counts an order whose voucher had been released.
func (m *metered) Redeem(ctx context.Context, event usecase.OrderEvent) (overused bool, err error) {
	overused, err = m.HoldUsecase.Redeem(ctx, event)
	if overused {
		m.overused.Add(ctx, 1)
	}
	return overused, err
}
