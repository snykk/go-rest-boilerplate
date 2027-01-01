package payment

import (
	"context"
	"log/slog"
	"maps"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/clock"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// store has a processing payment of every intent, saw the event "seen", and has the payments "paid" and "declined" to
// ask the provider about.
type store struct {
	usecase.PaymentRepository
}

// refundStore has no refund of any payment yet but of "refunded".
type refundStore struct {
	usecase.RefundRepository
}

func (refundStore) Open(_ context.Context, refund *domain.Refund) (*domain.Refund, error) {
	if refund.Stored().PaymentID == "refunded" {
		return refund, refund.Succeed("re_1")
	}
	return refund, nil
}

func (refundStore) Update(_ context.Context, _ string, change func(*domain.Refund) error) (*domain.Refund, error) {
	refund := domain.RestoreRefund(domain.RefundStored{State: domain.RefundPending})
	return refund, change(refund)
}

func (s store) Do(_ context.Context, work func(usecase.Repositories) error) error {
	return work(usecase.Repositories{Payments: s, Refunds: refundStore{}, WebhookEvents: s, Events: s})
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

func (store) ByID(_ context.Context, id string) (*domain.Payment, error) {
	return domain.RestorePayment(domain.PaymentStored{ID: id, State: domain.StateSucceeded}), nil
}

func (store) RefundSucceeded(context.Context, contract.RefundSucceeded) error { return nil }

func (store) RefundFailed(context.Context, contract.RefundFailed) error { return nil }

func (store) Unsettled(context.Context, time.Time, int) ([]string, error) {
	return []string{"paid", "declined"}, nil
}

// answers is a provider that has settled every intent: the first it is asked about was paid, the others failed.
type answers struct {
	usecase.Provider
	asked int
}

func (a *answers) Intent(context.Context, string) (usecase.IntentOutcome, error) {
	a.asked++
	return usecase.IntentOutcome{Settled: true, Paid: a.asked == 1}, nil
}

func (a *answers) Refund(context.Context, usecase.RefundRequest) (string, error) { return "re_1", nil }

func (store) Succeeded(context.Context, contract.PaymentSucceeded) error { return nil }

func (store) Failed(context.Context, contract.PaymentFailed) error { return nil }

// Each payment settled is counted with its result, whether the provider told of it or was asked, and so is each refund
// made or given up. What settles no payment and makes no refund is not.
func TestMetered(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	payments := newMetered(usecase.NewPaymentUsecase(usecase.PaymentDeps{
		Payments: store{},
		Unit:     store{},
		Provider: &answers{},
		Clock:    clock.Real{},
		IDs:      id.Generator{},
		Log:      slog.New(slog.DiscardHandler),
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

	if _, err := payments.ReconcilePayments(t.Context()); err != nil {
		t.Fatalf("ReconcilePayments = %v, want nil", err)
	}

	for _, paymentID := range []string{"a", "b", "refunded"} {
		if _, err := payments.RefundPayment(t.Context(), usecase.RefundInput{PaymentID: paymentID}); err != nil {
			t.Fatalf("RefundPayment = %v, want nil", err)
		}
	}
	if _, err := payments.FailRefund(t.Context(), usecase.RefundInput{PaymentID: "c"}, contract.FailureError); err != nil {
		t.Fatalf("FailRefund = %v, want nil", err)
	}

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &metrics); err != nil {
		t.Fatalf("Collect = %v, want nil", err)
	}
	got := map[string]int64{}
	for _, counter := range metrics.ScopeMetrics[0].Metrics {
		for _, point := range counter.Data.(metricdata.Sum[int64]).DataPoints {
			result, _ := point.Attributes.Value(attribute.Key("result"))
			got[counter.Name+" "+result.AsString()] = point.Value
		}
	}
	want := map[string]int64{
		"payments_total succeeded": 3,
		"payments_total failed":    2,
		"refunds_total succeeded":  2,
		"refunds_total failed":     1,
	}
	if !maps.Equal(got, want) {
		t.Errorf("metrics = %v, want %v", got, want)
	}
}
