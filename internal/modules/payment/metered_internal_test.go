package payment

import (
	"context"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// store has a processing payment of every intent, and saw the event "seen".
type store struct {
	usecase.PaymentRepository
}

func (s store) Do(_ context.Context, work func(usecase.Repositories) error) error {
	return work(usecase.Repositories{Payments: s, WebhookEvents: s, Events: s})
}

func (store) Seen(_ context.Context, eventID string) (bool, error) { return eventID == "seen", nil }

func (store) ByIntent(context.Context, string) (*domain.Payment, error) {
	return domain.RestorePayment(domain.PaymentStored{State: domain.StateProcessing}), nil
}

func (s store) Update(
	ctx context.Context, _ string, change func(*domain.Payment) error,
) (*domain.Payment, error) {
	payment, _ := s.ByIntent(ctx, "")
	return payment, change(payment)
}

func (store) Succeeded(context.Context, contract.PaymentSucceeded) error { return nil }

func (store) Failed(context.Context, contract.PaymentFailed) error { return nil }

// Each payment settled is counted with its result. An event that settles none is not.
func TestMetered(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	payments := newMetered(usecase.NewPaymentUsecase(usecase.PaymentDeps{
		Unit:  store{},
		Clock: clock.Real{},
		IDs:   id.Generator{},
		Log:   slog.New(slog.DiscardHandler),
	}), sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))

	for _, settlement := range []usecase.Settlement{
		{EventID: "1", Paid: true},
		{EventID: "2", Paid: true},
		{EventID: "3", FailureReason: "card_declined"},
		{EventID: "seen", Paid: true},
	} {
		if _, err := payments.SettlePayment(t.Context(), settlement); err != nil {
			t.Fatalf("SettlePayment = %v, want nil", err)
		}
	}

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &metrics); err != nil {
		t.Fatalf("Collect = %v, want nil", err)
	}
	counter := metrics.ScopeMetrics[0].Metrics[0]
	got := map[string]int64{}
	for _, point := range counter.Data.(metricdata.Sum[int64]).DataPoints {
		result, _ := point.Attributes.Value(attribute.Key("result"))
		got[result.AsString()] = point.Value
	}
	if counter.Name != "payments_total" || len(got) != 2 || got["succeeded"] != 2 || got["failed"] != 1 {
		t.Errorf("%s = %v, want payments_total of 2 succeeded and 1 failed", counter.Name, got)
	}
}
