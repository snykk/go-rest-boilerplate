//go:build integration

package app_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	inventorycontract "github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
)

// stockAlerts is the job that emails the customers who wait for a product.
const stockAlerts = "notification.stock-alerts"

// subscribe has the customer wait for the product.
func (s *shop) subscribe(t *testing.T, by customer, productID string) {
	t.Helper()
	wantStatus(t, s.do("POST", "/v1/products/"+productID+"/stock-alert", "", by.token), 204, "subscribe")
}

// count records onHand units of the product.
func (s *shop) count(t *testing.T, productID, onHand string) {
	t.Helper()
	recorder := s.do("PUT", "/v1/products/"+productID+"/stock", `{"on_hand":`+onHand+`}`, s.staff)
	wantStatus(t, recorder, 200, "count")
}

// wantAlerts fails the test unless count alerts wait, due or not.
func (s *shop) wantAlerts(t *testing.T, step string, count int) {
	t.Helper()
	var waiting int
	if err := s.deps.Pool.QueryRow(t.Context(), `SELECT count(*) FROM stock_alerts`).Scan(&waiting); err != nil {
		t.Fatalf("%s: count alerts = %v, want nil", step, err)
	}
	if waiting != count {
		t.Errorf("%s: alerts = %d, want %d", step, waiting, count)
	}
}

// Customers who wait for a product that is sold out get one email when it is counted again, however often the event
// comes, and none after that. One who then waits again gets another when a refund puts units back.
func TestServiceStockAlerts(t *testing.T) {
	const kind = "notification.back_in_stock"
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	grace := s.addCustomer(t, "grace")
	mug := s.addProduct(t, "MUG-01", 1250, 0, s.staff)
	wantMailed := func(step string, ada, grace int) {
		t.Helper()
		s.settle(t)
		s.runJob(t, stockAlerts)
		s.wantMailed(t, "ada@example.com", kind, step, ada)
		s.wantMailed(t, "grace@example.com", kind, step, grace)
	}

	for range 2 {
		s.subscribe(t, s.ada, mug)
	}
	s.subscribe(t, grace, mug)
	s.wantAlerts(t, "while it is sold out", 2)
	wantMailed("while it is sold out", 0, 0)
	s.count(t, mug, "2")
	s.settle(t)
	s.publishLast(t, inventorycontract.Stream)
	wantMailed("after the count", 1, 1)
	s.wantAlerts(t, "after the count", 0)
	if email := s.mailed(t, "ada@example.com", kind); !strings.Contains(email, "Mug MUG-01 is back in stock.") {
		t.Errorf("email = %s, want it to name the product", email)
	}
	s.publishLast(t, inventorycontract.Stream)
	wantMailed("after the event came again", 1, 1)

	s.setItem(t, mug, 2, grace.token)
	orderID := s.order(t, grace)
	payment := s.pay(grace, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)
	s.wantAvailable(t, mug, "after the order", 0)
	s.subscribe(t, s.ada, mug)
	wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.staff), 200, "cancel")
	wantMailed("after the refund", 2, 1)
	s.wantAlerts(t, "after the refund", 0)
}

// A customer who no longer waits gets no email, and only a customer can wait, for a product the store sells.
func TestServiceStockAlertRemoved(t *testing.T) {
	s := newShop(t)
	mug := s.addProduct(t, "MUG-01", 1250, 0, s.staff)
	target := "/v1/products/" + mug + "/stock-alert"
	s.subscribe(t, s.ada, mug)

	for range 2 {
		wantStatus(t, s.do("DELETE", target, "", s.ada.token), 204, "unsubscribe")
	}
	s.wantAlerts(t, "after the removal", 0)

	wantProblem(t, s.do("POST", target, "", s.staff), 403, "forbidden", "subscribe as staff")
	wantProblem(t, s.do("POST", target, "", ""), 401, "unauthenticated", "subscribe signed out")
	unknown := "/v1/products/" + s.ada.addressID + "/stock-alert"
	wantProblem(t, s.do("POST", unknown, "", s.ada.token), 404, "not_found", "subscribe to an unknown product")
}

// partialOutage is a mail server that refuses what goes to address while down is set.
type partialOutage struct {
	mailer.Sender
	address string
	down    atomic.Bool
}

func (p *partialOutage) Send(ctx context.Context, message mailer.Message) error {
	if p.down.Load() && message.To == p.address {
		return errors.New("451 try again later")
	}
	return p.Sender.Send(ctx, message)
}

// A customer whose email the mail server refuses holds up nobody else, and gets it at a later try, once.
func TestServiceStockAlertsAfterMailOutage(t *testing.T) {
	const kind = "notification.back_in_stock"
	s := newShop(t)
	outage := &partialOutage{Sender: s.mail, address: "ada@example.com"}
	outage.down.Store(true)
	s.deps.Sender = outage
	s.startProvider(t)
	s.startWorkers(t)
	grace := s.addCustomer(t, "grace")
	mug := s.addProduct(t, "MUG-01", 1250, 0, s.staff)
	s.subscribe(t, s.ada, mug)
	s.subscribe(t, grace, mug)
	s.count(t, mug, "5")
	s.settle(t)

	if err := s.job(t, stockAlerts).Run(t.Context()); err == nil {
		t.Errorf("%s = nil, want the mail server's error", stockAlerts)
	}
	s.wantMailed(t, "grace@example.com", kind, "during the outage", 1)
	s.wantAlerts(t, "during the outage", 1)

	outage.down.Store(false)
	s.runJob(t, stockAlerts)
	s.wantMailed(t, "ada@example.com", kind, "before the next try", 0)
	if _, err := s.deps.Pool.Exec(t.Context(), `UPDATE stock_alerts SET send_at = available_at`); err != nil {
		t.Fatalf("make the alert due = %v, want nil", err)
	}
	for range 2 {
		s.runJob(t, stockAlerts)
	}
	s.wantMailed(t, "ada@example.com", kind, "after the outage", 1)
	s.wantMailed(t, "grace@example.com", kind, "after the outage", 1)
	s.wantAlerts(t, "after the outage", 0)
}
