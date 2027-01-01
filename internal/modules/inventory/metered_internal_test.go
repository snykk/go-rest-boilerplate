package inventory

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory/usecase"
)

// shortStock is a store with no unit of anything, whose one reservation has been released.
type shortStock struct{ usecase.ReservationRepository }

func (shortStock) Create(context.Context, *domain.Reservation) error {
	return &contract.OutOfStockError{ProductIDs: []string{"product-1"}}
}

func (shortStock) Update(
	_ context.Context, _ string, change func(*domain.Reservation) error,
) ([]domain.StockUpdate, error) {
	return nil, change(domain.RestoreReservation(domain.ReservationStored{State: domain.StateReleased}))
}

// Do runs work on the store with an inbox that has seen nothing.
func (s shortStock) Do(_ context.Context, work func(usecase.Repositories) error) error {
	return work(usecase.Repositories{Reservations: s, Inbox: emptyInbox{}})
}

type emptyInbox struct{}

func (emptyInbox) Seen(context.Context, string) (bool, error) { return false, nil }

// The reservation use cases count a reservation refused for lack of stock and an oversold order, and nothing for a
// reservation refused for another reason.
func TestMetered(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	reservations := newMetered(usecase.NewReservationUsecase(usecase.ReservationDeps{
		Reservations: shortStock{},
		Unit:         shortStock{},
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
	}), sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))

	items := []domain.Item{{ProductID: "product-1", Quantity: 1}}
	if err := reservations.Reserve(t.Context(), "order-1", items, time.Now()); err == nil {
		t.Errorf("Reserve = nil, want an error")
	}
	if err := reservations.Reserve(t.Context(), "order-1", nil, time.Now()); err == nil {
		t.Errorf("Reserve of nothing = nil, want an error")
	}
	oversold, err := reservations.Commit(t.Context(), usecase.OrderEvent{ID: "event-1", OrderID: "order-1"})
	if err != nil || !oversold {
		t.Errorf("Commit = %t, %v, want true, nil", oversold, err)
	}

	for _, name := range []string{"stock_outs_total", "stock_oversold_total"} {
		if got := counted(t, reader, name); got != 1 {
			t.Errorf("%s = %d, want 1", name, got)
		}
	}
}

// counted returns the sum of the counter called name.
func counted(t *testing.T, reader sdkmetric.Reader, name string) int64 {
	t.Helper()
	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &metrics); err != nil {
		t.Fatalf("Collect = %v, want nil", err)
	}
	var total int64
	for _, scope := range metrics.ScopeMetrics {
		for _, instrument := range scope.Metrics {
			if sum, ok := instrument.Data.(metricdata.Sum[int64]); ok && instrument.Name == name {
				for _, point := range sum.DataPoints {
					total += point.Value
				}
			}
		}
	}
	return total
}
