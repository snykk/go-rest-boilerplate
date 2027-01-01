//go:build integration

package app_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
)

// wantHistory fails the test unless the order went through entries, oldest first, each a state followed by its note,
// such as "cancelled customer", and is in the state of the last.
func (s *shop) wantHistory(t *testing.T, orderID, step string, entries ...string) {
	t.Helper()
	recorder := s.do("GET", "/v1/orders/"+orderID, "", s.staff)
	wantStatus(t, recorder, 200, step)
	history, _ := field(t, recorder, "history").([]any)
	var got []string
	for _, item := range history {
		entry, _ := item.(map[string]any)
		got = append(got, strings.TrimSpace(fmt.Sprint(entry["state"], " ", entry["note"])))
	}
	if !slices.Equal(got, entries) {
		t.Errorf("%s: history = %q, want %q", step, got, entries)
	}
	if state, _ := field(t, recorder, "state").(string); !strings.HasPrefix(entries[len(entries)-1], state) {
		t.Errorf("%s: state = %s, want the one of %q", step, state, entries[len(entries)-1])
	}
}

// A customer finds a product, previews the cart with a voucher, checks out and pays. The provider's webhook makes the
// order paid, sells its stock, uses up its voucher and sends the customer one confirmation, however often it comes.
func TestServicePaidOrder(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug := s.addProduct(t, "MUG-01", 1250, 7, s.staff)
	s.create(t, "/v1/vouchers", voucherBody("WELCOME10"), s.staff)

	products := s.do("GET", "/v1/products", "", "")
	wantStatus(t, products, 200, "browse")
	if !strings.Contains(products.Body.String(), mug) {
		t.Errorf("products = %s, want %s among them", products.Body, mug)
	}
	s.setItem(t, mug, 2, s.ada.token)
	preview := s.do("POST", "/v1/checkout/preview", `{"voucher_code":"WELCOME10"}`, s.ada.token)
	wantStatus(t, preview, 200, "preview")
	placed := s.checkout(s.ada, "order", "WELCOME10")
	wantStatus(t, placed, 201, "check out")
	orderID, _ := field(t, placed, "id").(string)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	for _, amount := range []any{field(t, preview, "total"), field(t, placed, "total"), field(t, payment, "amount")} {
		if amount != 2250.0 {
			t.Errorf("amount = %v, want 2250 from the preview to the payment", amount)
		}
	}

	sent := provider.confirm(t, payment, fakepay.TokenSuccess)
	wantStatus(t, s.webhook(sent), 200, "the webhook again")
	s.settle(t)

	s.wantHistory(t, orderID, "after the payment", "pending", "paid")
	paid := s.do("GET", "/v1/orders/"+orderID, "", s.ada.token)
	if got, want := field(t, paid, "payment_id"), field(t, payment, "id"); got != want {
		t.Errorf("payment_id = %v, want %v", got, want)
	}
	s.wantEvents(t, "order_outbox", "after the payment", "order.placed", "order.paid")
	s.wantHeld(t, orderID, "after the payment", "committed", "redeemed")
	s.wantAvailable(t, mug, "after the payment", 5)
	s.wantCart(t, s.ada.token, "after the payment", 0, 0)
	confirmation := s.mailed(t, "ada@example.com", "notification.order_confirmation")
	for _, want := range []string{orderID, "2 x Mug", "USD 22.50"} {
		if !strings.Contains(confirmation, want) {
			t.Errorf("confirmation = %s, want %q in it", confirmation, want)
		}
	}

	s.publishAgain(t)
	s.settle(t)
	s.wantMailed(t, "ada@example.com", "notification.order_confirmation", "after the event came again", 1)
	cancel := s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token)
	wantProblem(t, cancel, 409, "invalid_transition", "cancel a paid order")
}

// A declined payment leaves the order pending, with the reason in its history, and the next payment pays it.
func TestServicePaidOrderAfterDecline(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	_, orderID := s.orderMugs(t)

	provider.confirm(t, s.pay(s.ada, orderID, "first"), fakepay.TokenDeclined)
	s.settle(t)
	s.wantHistory(t, orderID, "after the declined payment", "pending", "pending payment failed: card_declined")
	s.wantHeld(t, orderID, "after the declined payment", "ordered", "ordered")

	provider.confirm(t, s.pay(s.ada, orderID, "second"), fakepay.TokenSuccess)
	s.settle(t)
	s.wantHistory(t, orderID, "after the payment", "pending", "pending payment failed: card_declined", "paid")
	s.wantHeld(t, orderID, "after the payment", "committed", "redeemed")
}

// A payment that succeeds once the order's time is over, but before the order is cancelled for it, pays the order: the
// jobs that run afterwards take nothing from it.
func TestServicePaidOrderPastExpiry(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug, orderID := s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")

	s.letExpire(t, "orders", "reservations", "voucher_holds")
	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)
	for _, job := range []string{"order.expire", "inventory.release-expired", "voucher.release-expired"} {
		s.runJob(t, job)
	}
	s.settle(t)

	s.wantHistory(t, orderID, "after the jobs", "pending", "paid")
	s.wantHeld(t, orderID, "after the jobs", "committed", "redeemed")
	s.wantAvailable(t, mug, "after the jobs", 5)
}

// A payment that succeeds after the customer cancelled the order is recorded on it and refunded, and the order stays
// cancelled.
func TestServicePaidCancelledOrder(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug, orderID := s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token), 200, "cancel")

	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)

	s.wantHistory(t, orderID, "after the payment",
		"pending", "cancelled customer", "cancelled paid after it was cancelled", "cancelled payment refunded")
	s.wantEvents(t, "order_outbox", "after the payment", "order.placed", "order.cancelled", "order.refund_requested")
	s.wantRefund(t, s.ada.token, orderID, "after the payment", "succeeded", 2250)
	s.wantHeld(t, orderID, "after the payment", "released", "released")
	s.wantAvailable(t, mug, "after the payment", 7)
}
