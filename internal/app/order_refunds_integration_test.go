//go:build integration

package app_test

import (
	"encoding/json"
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
