//go:build integration

package app_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// publishRefunded puts the event of the refund of ada's order on the orders' stream, ahead of anything that leads to
// it.
func (s *shop) publishRefunded(t *testing.T, orderID string) {
	t.Helper()
	order := s.do("GET", "/v1/orders/"+orderID, "", s.ada.token)
	wantStatus(t, order, 200, "read the order")
	accountID, _ := field(t, order, "account_id").(string)
	eventID := id.New()
	payload, err := json.Marshal(contract.OrderRefunded{
		EventID:   eventID,
		OrderID:   orderID,
		AccountID: accountID,
		At:        time.Now().UTC(),
		Amount:    2250,
		Currency:  "USD",
	})
	if err != nil {
		t.Fatalf("Marshal = %v, want nil", err)
	}
	err = stream.NewPublisher(s.deps.Redis, 1000).To(contract.Stream).Publish(t.Context(), outbox.Event{
		ID:      eventID,
		Type:    contract.TypeOrderRefunded,
		Payload: payload,
		At:      time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("Publish = %v, want nil", err)
	}
}

// A refund that reaches the stock and the vouchers before the payment it follows waits for it: both are given back
// once, and nothing becomes a dead letter.
func TestServiceRefundBeforePaid(t *testing.T) {
	s := newShop(t)
	s.config.Stream.ClaimIdle, s.config.Stream.HandlerTimeout = 2*time.Second, 1500*time.Millisecond
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug, orderID := s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	s.settle(t)

	s.publishRefunded(t, orderID)
	eventually(t, "the stock and the vouchers waiting with the refund", func() bool {
		pending := 0
		for _, group := range []string{"inventory", "voucher"} {
			waiting, err := s.deps.Redis.XPending(t.Context(), contract.Stream, group).Result()
			if err == nil && waiting.Count == 1 {
				pending++
			}
		}
		return pending == 2
	})
	s.wantHeld(t, orderID, "before the payment", "ordered", "ordered")
	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)

	s.wantHeld(t, orderID, "after the payment", "restocked", "returned")
	s.wantAvailable(t, mug, "after the payment", 7)
	s.wantVoucherUse(t, "after the payment", 0)
	if dead := s.deps.Redis.XLen(t.Context(), stream.DeadLetter(contract.Stream)).Val(); dead != 0 {
		t.Errorf("dead letters = %d, want 0", dead)
	}
}

// A customer who cancels a paid order gets the whole amount back, once however often the event comes, and one email
// about it. The stock and the voucher are then as before the checkout, so the voucher can be used again. A shipped
// order cannot be cancelled.
func TestServiceRefundsCancelledOrder(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug, orderID := s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)

	cancel := s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token)
	wantStatus(t, cancel, 200, "cancel")
	if state := field(t, cancel, "state"); state != "refund_pending" {
		t.Errorf("state = %v, want refund_pending", state)
	}
	s.settle(t)
	s.publishAgain(t)
	s.settle(t)

	s.wantHistory(t, orderID, "after the refund", "pending", "paid", "refund_pending customer", "refunded")
	s.wantEvents(t, "order_outbox", "after the refund",
		"order.placed", "order.paid", "order.refund_requested", "order.refunded")
	s.wantRefund(t, s.ada.token, orderID, "after the refund", "succeeded", 2250)
	if got := provider.refunded(t, payment); got != 2250 {
		t.Errorf("refunded at the provider = %d, want 2250", got)
	}
	s.wantHeld(t, orderID, "after the refund", "restocked", "returned")
	s.wantAvailable(t, mug, "after the refund", 7)
	s.wantMailed(t, "ada@example.com", "notification.order_refund", "after the refund came again", 1)
	s.wantMailed(t, "ada@example.com", "notification.order_cancellation", "after the refund", 0)
	email := s.mailed(t, "ada@example.com", "notification.order_refund")
	if !strings.Contains(email, orderID) || !strings.Contains(email, "USD 22.50") {
		t.Errorf("email = %s, want the order and its amount", email)
	}

	s.setItem(t, mug, 2, s.ada.token)
	again := s.checkout(s.ada, "again", "WELCOME10")
	wantStatus(t, again, 201, "check out with the voucher again")
	orderID, _ = field(t, again, "id").(string)
	provider.confirm(t, s.pay(s.ada, orderID, "pay again"), fakepay.TokenSuccess)
	s.settle(t)
	shipped := s.do("POST", "/v1/orders/"+orderID+"/ship", `{"tracking":"JNE 0042"}`, s.staff)
	wantStatus(t, shipped, 200, "ship")
	cancel = s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token)
	wantProblem(t, cancel, 409, "invalid_transition", "cancel a shipped order")
}

// A paid order that is cancelled while the provider makes no refunds waits for its refund, where staff find it, with
// its stock and its voucher still used. Once the provider is back and the event is replayed, it is refunded.
func TestServiceRefundWaitsForProvider(t *testing.T) {
	s := newShop(t)
	s.giveUpSoon()
	provider := s.startProvider(t)
	provider.refundsDown.Store(true)
	s.startWorkers(t)
	mug, orderID := s.payOrder(t, provider)

	wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.staff), 200, "cancel")
	s.settle(t)
	s.wantHistory(t, orderID, "with the provider down", "pending", "paid", "refund_pending staff")
	s.wantOrdersIn(t, "refund_pending", "with the provider down", 1)
	s.wantRefund(t, s.staff, orderID, "with the provider down", "failed", 2250)
	s.wantHeld(t, orderID, "with the provider down", "committed", "redeemed")

	provider.refundsDown.Store(false)
	s.replayDead(t, contract.TypeOrderRefundRequested)
	s.settle(t)

	s.wantHistory(t, orderID, "with the provider back", "pending", "paid", "refund_pending staff", "refunded")
	s.wantOrdersIn(t, "refund_pending", "with the provider back", 0)
	s.wantHeld(t, orderID, "with the provider back", "restocked", "returned")
	s.wantAvailable(t, mug, "with the provider back", 7)
}
