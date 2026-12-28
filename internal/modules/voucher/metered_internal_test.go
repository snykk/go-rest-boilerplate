package voucher

import (
	"context"
	"io"
	"log/slog"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

// oneHold is a store whose one hold it keeps, with an inbox that has seen nothing.
type oneHold struct {
	usecase.HoldRepository
	hold *domain.Hold
}

func (s oneHold) Update(_ context.Context, _ string, change func(*domain.Hold) error) error {
	return change(s.hold)
}

// Do runs work on the store itself.
func (s oneHold) Do(_ context.Context, work func(usecase.Repositories) error) error {
	return work(usecase.Repositories{Holds: s, Inbox: emptyInbox{}})
}

type emptyInbox struct{}

func (emptyInbox) Seen(context.Context, string) (bool, error) { return false, nil }

// Redeem counts the paid order whose use had been released, and not one whose use was still its own.
func TestMetered(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	store := oneHold{hold: domain.RestoreHold(domain.HoldStored{State: domain.StateReleased})}
	holds := newMetered(usecase.NewHoldUsecase(usecase.HoldDeps{
		Unit: store,
		Log:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}), sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))

	for _, step := range []struct {
		event string
		want  bool
	}{{event: "event-1", want: true}, {event: "event-2"}} {
		overused, err := holds.Redeem(t.Context(), usecase.OrderEvent{ID: step.event, OrderID: "order-1"})
		if err != nil || overused != step.want {
			t.Errorf("%s: Redeem = %t, %v, want %t, nil", step.event, overused, err, step.want)
		}
	}

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &metrics); err != nil {
		t.Fatalf("Collect = %v, want nil", err)
	}
	if len(metrics.ScopeMetrics) != 1 || len(metrics.ScopeMetrics[0].Metrics) != 1 {
		t.Fatalf("metrics = %+v, want one counter", metrics.ScopeMetrics)
	}
	counter := metrics.ScopeMetrics[0].Metrics[0]
	sum, ok := counter.Data.(metricdata.Sum[int64])
	if !ok || counter.Name != "voucher_overused_total" || len(sum.DataPoints) != 1 || sum.DataPoints[0].Value != 1 {
		t.Errorf("counter = %+v, want voucher_overused_total at 1", counter)
	}
}
