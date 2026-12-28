package order

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// metered is the order use cases with their business metrics: orders_placed_total counts the orders placed, and
// orders_cancelled_total those cancelled, by reason.
type metered struct {
	*usecase.OrderUsecase
	placed    metric.Int64Counter
	cancelled metric.Int64Counter
}

func newMetered(next *usecase.OrderUsecase, meterProvider metric.MeterProvider) *metered {
	meter := meterProvider.Meter("order")
	counter := func(name, description string) metric.Int64Counter {
		created, err := meter.Int64Counter(name, metric.WithDescription(description), metric.WithUnit("{order}"))
		if err != nil {
			otel.Handle(err)
		}
		return created
	}
	return &metered{
		OrderUsecase: next,
		placed:       counter("orders_placed_total", "Orders placed."),
		cancelled:    counter("orders_cancelled_total", "Orders cancelled before they were paid."),
	}
}

// Checkout counts the order it places.
func (m *metered) Checkout(ctx context.Context, input usecase.CheckoutInput) (usecase.OrderView, error) {
	order, err := m.OrderUsecase.Checkout(ctx, input)
	if err == nil {
		m.placed.Add(ctx, 1)
	}
	return order, err
}

// CancelOrder counts the order it cancels, for a customer or for staff.
func (m *metered) CancelOrder(ctx context.Context, caller usecase.Caller, orderID string) (usecase.OrderView, error) {
	order, err := m.OrderUsecase.CancelOrder(ctx, caller, orderID)
	if err == nil {
		m.countCancelled(ctx, 1, order.History[len(order.History)-1].Note)
	}
	return order, err
}

// ExpireOrders counts the orders it cancels.
func (m *metered) ExpireOrders(ctx context.Context) (int, error) {
	expired, err := m.OrderUsecase.ExpireOrders(ctx)
	if expired > 0 {
		m.countCancelled(ctx, expired, contract.ReasonExpired)
	}
	return expired, err
}

func (m *metered) countCancelled(ctx context.Context, count int, reason string) {
	m.cancelled.Add(ctx, int64(count), metric.WithAttributes(attribute.String("reason", reason)))
}
