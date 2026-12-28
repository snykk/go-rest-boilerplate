package inventory

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

// metered is the reservation use cases with their business metrics: stock_outs_total counts the reservations refused
// for lack of stock, and stock_oversold_total the paid orders whose reservation had been released.
type metered struct {
	*usecase.ReservationUsecase
	stockOuts metric.Int64Counter
	oversold  metric.Int64Counter
}

func newMetered(next *usecase.ReservationUsecase, meterProvider metric.MeterProvider) *metered {
	meter := meterProvider.Meter("inventory")
	return &metered{
		ReservationUsecase: next,
		stockOuts:          counter(meter, "stock_outs_total", "Reservations refused for lack of stock.", "{reservation}"),
		oversold:           counter(meter, "stock_oversold_total", "Paid orders whose stock had been released.", "{order}"),
	}
}

func counter(meter metric.Meter, name, description, unit string) metric.Int64Counter {
	instrument, err := meter.Int64Counter(name, metric.WithDescription(description), metric.WithUnit(unit))
	if err != nil {
		otel.Handle(err)
	}
	return instrument
}

// Reserve counts a reservation refused for lack of stock.
func (m *metered) Reserve(ctx context.Context, orderID string, items []domain.Item, expiresAt time.Time) error {
	err := m.ReservationUsecase.Reserve(ctx, orderID, items, expiresAt)
	if _, short := errors.AsType[*contract.OutOfStockError](err); short {
		m.stockOuts.Add(ctx, 1)
	}
	return err
}

// Commit counts an oversold order.
func (m *metered) Commit(ctx context.Context, event usecase.OrderEvent) (oversold bool, err error) {
	oversold, err = m.ReservationUsecase.Commit(ctx, event)
	if oversold {
		m.oversold.Add(ctx, 1)
	}
	return oversold, err
}
