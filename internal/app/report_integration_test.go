//go:build integration

package app_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
)

// wantSales fails the test unless the sales report of the last 30 days counts orders, revenue and refunds.
func (s *shop) wantSales(t *testing.T, step string, orders, revenue, refunds float64) {
	t.Helper()
	recorder := s.do("GET", "/v1/reports/sales", "", s.staff)
	wantStatus(t, recorder, 200, step)
	got := field(t, recorder, "totals")
	want := []any{map[string]any{
		"currency": "USD",
		"orders":   orders,
		"revenue":  revenue,
		"refunds":  refunds,
		"net":      revenue - refunds,
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: totals = %v, want %v", step, got, want)
	}
}

// The report counts the orders that were paid and what went back to customers, each once however often its event comes.
// A store that sold before it had the report starts with the sales its stream still holds. Customers cannot read it.
func TestServiceSalesReport(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	stop := run(t, s.service.Consumers())
	run(t, s.service.Relays())
	mug, cancelled := s.payOrder(t, provider)
	s.setItem(t, mug, 1, s.ada.token)
	provider.confirm(t, s.pay(s.ada, s.order(t, s.ada), "pay another"), fakepay.TokenSuccess)
	s.settle(t)
	wantStatus(t, s.do("POST", "/v1/orders/"+cancelled+"/cancel", "", s.ada.token), 200, "cancel")
	s.settle(t)

	s.wantSales(t, "after the refund", 2, 3500, 2250)
	s.publishAllAgain(t)
	s.settle(t)
	s.wantSales(t, "after every event came again", 2, 3500, 2250)

	stop()
	if err := s.deps.Redis.XGroupDestroy(t.Context(), contract.Stream, "report").Err(); err != nil {
		t.Fatalf("XGROUP DESTROY = %v, want nil", err)
	}
	if _, err := s.deps.Pool.Exec(t.Context(), `TRUNCATE sales_daily, report_inbox`); err != nil {
		t.Fatalf("empty the report = %v, want nil", err)
	}
	run(t, s.service.Consumers())
	s.settle(t)
	s.wantSales(t, "in a store that sold before", 2, 3500, 2250)

	future := time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	wantProblem(t, s.do("GET", "/v1/reports/sales?from="+future, "", s.staff), 400, "invalid_query", "a future period")
	wantProblem(t, s.do("GET", "/v1/reports/sales", "", s.ada.token), 403, "forbidden", "read as a customer")
}
