package order

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// metered is the order use cases with their business metrics: orders_placed_total counts the orders placed,
// orders_paid_total those paid and orders_cancelled_total those cancelled, by reason; revenue_minor_units_total adds up
// what the paid ones cost, by currency.
type metered struct {
	*usecase.OrderUsecase
	placed    metric.Int64Counter
	paid      metric.Int64Counter
	revenue   metric.Int64Counter
	cancelled metric.Int64Counter
}

func newMetered(next *usecase.OrderUsecase, meterProvider metric.MeterProvider) *metered {
	meter := meterProvider.Meter("order")
	counter := func(name, description, unit string) metric.Int64Counter {
		created, err := meter.Int64Counter(name, metric.WithDescription(description), metric.WithUnit(unit))
		if err != nil {
			otel.Handle(err)
		}
		return created
	}
	return &metered{
		OrderUsecase: next,
		placed:       counter("orders_placed_total", "Orders placed.", "{order}"),
		paid:         counter("orders_paid_total", "Orders paid.", "{order}"),
		revenue:      counter("revenue_minor_units_total", "What the paid orders cost.", "{minor_unit}"),
		cancelled:    counter("orders_cancelled_total", "Orders cancelled before they were paid.", "{order}"),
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

// MarkPaid counts the order it makes paid, and its total as revenue.
func (m *metered) MarkPaid(
	ctx context.Context, event usecase.PaymentEvent,
) (order usecase.OrderView, paid bool, err error) {
	order, paid, err = m.OrderUsecase.MarkPaid(ctx, event)
	if paid {
		m.paid.Add(ctx, 1)
		m.revenue.Add(ctx, order.Total, metric.WithAttributes(attribute.String("currency", order.Currency)))
	}
	return order, paid, err
}

// CancelOrder counts the pending order it cancels, for a customer or for staff. A paid one is not counted: it was not
// cancelled before it was paid.
func (m *metered) CancelOrder(ctx context.Context, caller usecase.Caller, orderID string) (usecase.OrderView, error) {
	order, err := m.OrderUsecase.CancelOrder(ctx, caller, orderID)
	if err == nil && order.State == domain.StateCancelled {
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
