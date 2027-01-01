//go:build integration

package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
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

// A payment an order asks the money back of is refunded at the provider, once however often the event comes.
func TestServiceRefundsPayment(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	orderID := s.orderMug(t)
	payment := s.pay(s.ada, orderID, "pay")
	provider.confirm(t, payment, fakepay.TokenSuccess)
	s.settle(t)
	s.wantRefund(t, s.ada.token, orderID, "before the refund", "", 0)

	paymentID, _ := field(t, payment, "id").(string)
	requested := contract.OrderRefundRequested{
		EventID:   id.New(),
		OrderID:   orderID,
		PaymentID: paymentID,
		At:        time.Now(),
		Amount:    1250,
		Currency:  "USD",
		Reason:    contract.RefundReasonOrderCancelled,
	}
	payload, err := json.Marshal(requested)
	if err != nil {
		t.Fatalf("Marshal = %v, want nil", err)
	}
	err = pgx.BeginFunc(t.Context(), s.deps.Pool, func(transaction pgx.Tx) error {
		return outbox.Append(t.Context(), transaction, "order_outbox", outbox.Event{
			ID:      requested.EventID,
			Type:    contract.TypeOrderRefundRequested,
			Payload: payload,
			At:      requested.At,
		})
	})
	if err != nil {
		t.Fatalf("append = %v, want nil", err)
	}
	s.settle(t)
	s.publishAgain(t)
	s.settle(t)

	for _, token := range []string{s.ada.token, s.staff} {
		s.wantRefund(t, token, orderID, "after the refund", "succeeded", 1250)
	}
	if got := provider.refunded(t, payment); got != 1250 {
		t.Errorf("refunded at the provider = %d, want 1250", got)
	}
	s.wantEvents(t, "payment_outbox", "after the refund", "payment.succeeded", "payment.refund_succeeded")
}
