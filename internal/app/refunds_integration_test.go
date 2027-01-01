//go:build integration

package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// refunded returns how much of the payment the provider has given back.
func (p *provider) refunded(t *testing.T, payment *httptest.ResponseRecorder) int64 {
	t.Helper()
	intentID, _ := field(t, payment, "intent_id").(string)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, p.url+"/v1/payment_intents/"+intentID, nil)
	if err != nil {
		t.Fatalf("NewRequest = %v, want nil", err)
	}
	request.Header.Set("Authorization", "Bearer "+providerKey)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("get intent = %v, want nil", err)
	}
	defer func() { _ = response.Body.Close() }()
	var intent struct {
		Refunded int64 `json:"refunded"`
	}
	if err := json.NewDecoder(response.Body).Decode(&intent); err != nil || response.StatusCode != 200 {
		t.Fatalf("intent = %d, %v, want 200 and an intent", response.StatusCode, err)
	}
	return intent.Refunded
}

// wantRefund fails the test unless the caller whose token it is given sees the order's one payment with a refund of
// amount in state, or with none when state is "".
func (s *shop) wantRefund(t *testing.T, token, orderID, step, state string, amount float64) {
	t.Helper()
	recorder := s.do("GET", "/v1/orders/"+orderID+"/payment", "", token)
	wantStatus(t, recorder, 200, step)
	items, _ := field(t, recorder, "items").([]any)
	if len(items) != 1 {
		t.Fatalf("%s: payments = %s, want one", step, recorder.Body)
	}
	payment, _ := items[0].(map[string]any)
	refund, ok := payment["refund"].(map[string]any)
	if state == "" {
		if ok {
			t.Errorf("%s: refund = %v, want none", step, refund)
		}
		return
	}
	if refund["state"] != state || refund["amount"] != amount {
		t.Errorf("%s: refund = %v, want %v %s", step, refund, amount, state)
	}
}

// A payment that succeeds once its order's time ran out and the order was cancelled for it is refunded at the provider,
// once however often the events come. The order says so, and what it held stays given back.
func TestServiceRefundsLatePayment(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug, orderID := s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	s.letExpire(t, "orders")
	s.runJob(t, "order.expire")
	s.settle(t)
	s.wantRefund(t, s.ada.token, orderID, "before the payment", "", 0)

	sent := provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)
	wantStatus(t, s.webhook(sent), 200, "the webhook again")
	s.publishAgain(t)
	s.settle(t)

	for _, token := range []string{s.ada.token, s.staff} {
		s.wantRefund(t, token, orderID, "after the payment", "succeeded", 2250)
	}
	if got := provider.refunded(t, payment); got != 2250 {
		t.Errorf("refunded at the provider = %d, want 2250", got)
	}
	s.wantHistory(t, orderID, "after the payment",
		"pending", "cancelled expired", "cancelled paid after it was cancelled", "cancelled payment refunded")
	s.wantEvents(t, "order_outbox", "after the payment", "order.placed", "order.cancelled", "order.refund_requested")
	s.wantEvents(t, "payment_outbox", "after the payment", "payment.succeeded", "payment.refund_succeeded")
	s.wantHeld(t, orderID, "after the payment", "released", "released")
	s.wantAvailable(t, mug, "after the payment", 7)
}

// giveUpSoon makes an event a dead letter after two deliveries, a few seconds apart.
func (s *shop) giveUpSoon() {
	s.config.Stream.MaxDeliveries = 2
	s.config.Stream.ClaimIdle, s.config.Stream.HandlerTimeout = 2*time.Second, 1500*time.Millisecond
	s.config.Payment.Call.Backoff = time.Millisecond
}

// replayDead puts the one dead letter of the orders' stream, which must be of eventType, back on it.
func (s *shop) replayDead(t *testing.T, eventType string) {
	t.Helper()
	dead, err := s.deps.Redis.XRange(t.Context(), stream.DeadLetter(contract.Stream), "-", "+").Result()
	if err != nil || len(dead) != 1 || dead[0].Values["type"] != eventType {
		t.Fatalf("dead letters = %v, %v, want one %s", dead, err, eventType)
	}
	replayed := &goredis.XAddArgs{Stream: contract.Stream, Values: stream.OriginalFields(dead[0])}
	if err := s.deps.Redis.XAdd(t.Context(), replayed).Err(); err != nil {
		t.Fatalf("XADD = %v, want nil", err)
	}
}

// A refund the provider cannot make for as long as it is tried is given up and announced, and its event is a dead
// letter. Replayed once the provider is back, it is made after all.
func TestServiceRefundsAfterProviderOutage(t *testing.T) {
	s := newShop(t)
	s.giveUpSoon()
	provider := s.startProvider(t)
	provider.refundsDown.Store(true)
	s.startWorkers(t)
	_, orderID := s.orderMugs(t)
	payment := s.pay(s.ada, orderID, "pay")
	wantStatus(t, payment, 201, "pay")
	wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token), 200, "cancel")

	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)

	s.wantRefund(t, s.staff, orderID, "with the provider down", "failed", 2250)
	s.wantEvents(t, "payment_outbox", "with the provider down", "payment.succeeded", "payment.refund_failed")
	var reason string
	err := s.deps.Pool.QueryRow(t.Context(),
		`SELECT payload->>'reason' FROM payment_outbox WHERE type = 'payment.refund_failed'`).Scan(&reason)
	if err != nil || reason != "provider_unavailable" {
		t.Errorf("reason = %q, %v, want provider_unavailable", reason, err)
	}

	provider.refundsDown.Store(false)
	s.replayDead(t, contract.TypeOrderRefundRequested)
	s.settle(t)

	s.wantRefund(t, s.staff, orderID, "with the provider back", "succeeded", 2250)
	if got := provider.refunded(t, payment); got != 2250 {
		t.Errorf("refunded at the provider = %d, want 2250", got)
	}
	s.wantHistory(t, orderID, "with the provider back",
		"pending", "cancelled customer", "cancelled paid after it was cancelled", "cancelled payment refunded")
}
