package fakepay_test

import (
	"fmt"
	"net/http"
	"testing"
)

// A paid intent is refunded up to its amount, once per idempotency key. One that was not paid is not refunded.
func TestProviderCreateRefund(t *testing.T) {
	inBubble(t, false, func(t *testing.T, f *fixture) {
		intentID := f.intent(t)
		refund := func(amount int, key string) (method, target, body, idempotencyKey string) {
			return "POST", "/v1/refunds", fmt.Sprintf(`{"intent_id":%q,"amount":%d}`, intentID, amount), key
		}
		wantStatus(t, f.call(refund(1000, "early")), http.StatusConflict, "intent_not_paid")
		f.confirm(t, intentID, "tok_silent")

		first := f.call(refund(1000, "key-1"))
		wantStatus(t, first, http.StatusCreated, "")
		if field(t, first, "status") != "succeeded" || field(t, first, "amount") != 1000.0 {
			t.Errorf("refund = %s, want 1000 refunded", first.Body)
		}
		if again := f.call(refund(1000, "key-1")); field(t, again, "id") != field(t, first, "id") {
			t.Errorf("repeat = %s, want the refund %s", again.Body, first.Body)
		}
		wantStatus(t, f.call(refund(1250, "key-1")), http.StatusUnprocessableEntity, "idempotency_key_reused")
		wantStatus(t, f.call(refund(1251, "key-2")), http.StatusUnprocessableEntity, "refund_too_large")
		wantStatus(t, f.call(refund(1250, "key-3")), http.StatusCreated, "")
		if got := f.call("GET", "/v1/payment_intents/"+intentID, "", ""); field(t, got, "refunded") != 2250.0 {
			t.Errorf("intent = %s, want 2250 refunded", got.Body)
		}

		wantStatus(t, f.call(refund(1, "")), http.StatusBadRequest, "idempotency_key_required")
		unknown := f.call("POST", "/v1/refunds", `{"intent_id":"pi_unknown","amount":1}`, "key-4")
		wantStatus(t, unknown, http.StatusNotFound, "intent_not_found")
	})
}
