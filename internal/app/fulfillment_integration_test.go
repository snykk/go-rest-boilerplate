//go:build integration

package app_test

import (
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
)

// payOrder orders two mugs as ada with a voucher and pays them. It returns the IDs of the product and the order.
func (s *shop) payOrder(t *testing.T, provider *provider) (mug, orderID string) {
	t.Helper()
	mug, orderID = s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)
	return mug, orderID
}

// wantOrdersIn fails the test unless staff find want orders in state.
func (s *shop) wantOrdersIn(t *testing.T, state, step string, want float64) {
	t.Helper()
	recorder := s.do("GET", "/v1/orders?state="+state, "", s.staff)
	wantStatus(t, recorder, 200, step)
	if total := field(t, recorder, "total"); total != want {
		t.Errorf("%s: %s orders = %v, want %v", step, state, total, want)
	}
}

// Staff find a paid order by its state, ship it with a tracking and then deliver it, once each, and its customer gets
// one email of each step, however often the event comes. A customer can do neither.
func TestServiceFulfillsOrder(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	_, orderID := s.payOrder(t, provider)
	target, shipment := "/v1/orders/"+orderID, `{"tracking":"JNE 0042"}`
	s.wantOrdersIn(t, "paid", "after the payment", 1)

	wantProblem(t, s.do("POST", target+"/ship", shipment, s.ada.token), 403, "forbidden", "ship as the customer")
	wantProblem(t, s.do("POST", target+"/deliver", "", s.staff), 409, "invalid_transition", "deliver too early")
	shipped := s.do("POST", target+"/ship", shipment, s.staff)
	wantStatus(t, shipped, 200, "ship")
	if tracking := field(t, shipped, "tracking"); tracking != "JNE 0042" {
		t.Errorf("tracking = %v, want JNE 0042", tracking)
	}
	wantProblem(t, s.do("POST", target+"/ship", shipment, s.staff), 409, "invalid_transition", "ship again")
	s.wantOrdersIn(t, "paid", "after the shipment", 0)
	s.wantOrdersIn(t, "shipped", "after the shipment", 1)
	s.settle(t)
	s.publishAgain(t)
	s.settle(t)
	s.wantMailed(t, "ada@example.com", "notification.order_shipment", "after the shipment came again", 1)
	email := s.mailed(t, "ada@example.com", "notification.order_shipment")
	if !strings.Contains(email, orderID) || !strings.Contains(email, "JNE 0042") {
		t.Errorf("email = %s, want the order and its tracking", email)
	}

	wantProblem(t, s.do("POST", target+"/deliver", "", s.ada.token), 403, "forbidden", "deliver as the customer")
	wantStatus(t, s.do("POST", target+"/deliver", "", s.staff), 200, "deliver")
	s.settle(t)

	s.wantHistory(t, orderID, "after the delivery", "pending", "paid", "shipped", "delivered")
	s.wantEvents(t, "order_outbox", "after the delivery",
		"order.placed", "order.paid", "order.shipped", "order.delivered")
	s.publishAgain(t)
	s.settle(t)
	s.wantMailed(t, "ada@example.com", "notification.order_delivery", "after the delivery came again", 1)
	if email := s.mailed(t, "ada@example.com", "notification.order_delivery"); !strings.Contains(email, "- Mug") {
		t.Errorf("email = %s, want the product", email)
	}
}
