package order

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/usecase"
)

// store is a shop with one product in the cart of its one account. It keeps its last order.
type store struct {
	usecase.OrderRepository
	usecase.Events
	usecase.Vouchers
	order *domain.Order
}

func (s *store) Create(_ context.Context, order *domain.Order) error {
	s.order = order
	return nil
}

func (s *store) Update(_ context.Context, _ string, change func(*domain.Order) error) (*domain.Order, error) {
	return s.order, change(s.order)
}

func (s *store) Expired(context.Context, time.Time, int) ([]string, error) {
	return []string{"order-1"}, nil
}

// Do runs work on the store itself.
func (s *store) Do(_ context.Context, work func(usecase.Repositories) error) error {
	return work(usecase.Repositories{Orders: s, Events: s, Inbox: s})
}

func (s *store) Placed(context.Context, contract.OrderPlaced) error { return nil }

func (s *store) Paid(context.Context, contract.OrderPaid) error { return nil }

func (s *store) Seen(context.Context, string) (bool, error) { return false, nil }

func (s *store) Cancelled(context.Context, contract.OrderCancelled) error { return nil }

func (s *store) RefundRequested(context.Context, contract.OrderRefundRequested) error { return nil }

func (s *store) Items(context.Context, string) ([]usecase.Item, error) {
	return []usecase.Item{{ProductID: "mug", Quantity: 1}}, nil
}

func (s *store) Active(context.Context, []string) (map[string]usecase.Product, error) {
	return map[string]usecase.Product{"mug": {Name: "Mug", Price: 1250, Currency: "USD"}}, nil
}

func (s *store) Address(context.Context, string, string) (domain.Address, error) {
	return domain.Address{}, nil
}

// stock has units of everything.
type stock struct{}

func (stock) Reserve(context.Context, string, []usecase.Item, time.Time) error { return nil }

func (stock) Release(context.Context, string) error { return nil }

type now struct{}

func (now) Now() time.Time { return time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) }

func (now) NewID() string { return "order-1" }

// Each order placed is counted, each one paid with what it cost, and each one cancelled with its reason. A cancel that
// is refused is not, nor is a second payment or the cancel of a paid order.
func TestMetered(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	shop := &store{}
	orders := newMetered(usecase.NewOrderUsecase(usecase.OrderDeps{
		Orders:    shop,
		Unit:      shop,
		Carts:     shop,
		Products:  shop,
		Addresses: shop,
		Vouchers:  shop,
		Stock:     stock{},
		Clock:     now{},
		IDs:       now{},
		Log:       slog.New(slog.DiscardHandler),
	}), sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	customer, staff := usecase.Caller{AccountID: "account-1"}, usecase.Caller{AccountID: "staff-1", Staff: true}
	checkout := func() {
		t.Helper()
		if _, err := orders.Checkout(t.Context(), usecase.CheckoutInput{AccountID: "account-1"}); err != nil {
			t.Fatalf("Checkout = %v, want nil", err)
		}
	}

	for _, caller := range []usecase.Caller{customer, staff} {
		checkout()
		if _, err := orders.CancelOrder(t.Context(), caller, "order-1"); err != nil {
			t.Fatalf("CancelOrder = %v, want nil", err)
		}
	}
	if _, err := orders.CancelOrder(t.Context(), customer, "order-1"); err == nil {
		t.Error("CancelOrder again = nil, want an error")
	}
	checkout()
	if expired, err := orders.ExpireOrders(t.Context()); expired != 1 || err != nil {
		t.Fatalf("ExpireOrders = %d, %v, want 1, nil", expired, err)
	}
	checkout()
	for range 2 {
		if _, _, err := orders.MarkPaid(t.Context(), usecase.PaymentEvent{OrderID: "order-1"}); err != nil {
			t.Fatalf("MarkPaid = %v, want nil", err)
		}
	}
	if order, err := orders.CancelOrder(t.Context(), customer, "order-1"); order.State != domain.StateRefundPending {
		t.Fatalf("CancelOrder = %s, %v, want it %s", order.State, err, domain.StateRefundPending)
	}

	got := collect(t, reader)
	want := map[string]int64{
		"orders_placed_total ":            4,
		"orders_paid_total ":              1,
		"revenue_minor_units_total USD":   1250,
		"orders_cancelled_total customer": 1,
		"orders_cancelled_total staff":    1,
		"orders_cancelled_total expired":  1,
	}
	if len(got) != len(want) {
		t.Errorf("metrics = %v, want %v", got, want)
	}
	for series, count := range want {
		if got[series] != count {
			t.Errorf("%s= %d, want %d", series, got[series], count)
		}
	}
}

// collect returns the value of each counter series reader has, by the counter's name and its reason or currency.
func collect(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &metrics); err != nil {
		t.Fatalf("Collect = %v, want nil", err)
	}
	series := map[string]int64{}
	for _, scope := range metrics.ScopeMetrics {
		for _, counter := range scope.Metrics {
			sum, ok := counter.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("%s = %T, want a counter", counter.Name, counter.Data)
			}
			for _, point := range sum.DataPoints {
				reason, _ := point.Attributes.Value(attribute.Key("reason"))
				currency, _ := point.Attributes.Value(attribute.Key("currency"))
				series[counter.Name+" "+reason.AsString()+currency.AsString()] = point.Value
			}
		}
	}
	return series
}
