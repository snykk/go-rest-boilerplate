package fakepay_test

import (
	"net/http"
	"testing"
)

// The merchant's calls need the API key; the buyer's confirmation does not.
func TestProviderAuthentication(t *testing.T) {
	inBubble(t, false, func(t *testing.T, f *fixture) {
		intentID := f.intent(t)

		wantStatus(t, f.buyer("POST", "/v1/payment_intents", intentBody), http.StatusUnauthorized, "unauthenticated")
		wantStatus(t, f.buyer("GET", "/v1/payment_intents/"+intentID, ""), http.StatusUnauthorized, "unauthenticated")
		wantStatus(t, f.buyer("POST", "/v1/refunds", `{}`), http.StatusUnauthorized, "unauthenticated")
		f.confirm(t, intentID, "tok_silent")
		wantStatus(t, f.buyer("GET", "/health", ""), http.StatusOK, "")
	})
}

// An idempotency key creates one intent however often it is sent, and is refused with another body.
func TestProviderCreateIntent(t *testing.T) {
	inBubble(t, false, func(t *testing.T, f *fixture) {
		first := f.call("POST", "/v1/payment_intents", intentBody, "key-1")
		wantStatus(t, first, http.StatusCreated, "")
		intentID, _ := field(t, first, "id").(string)
		confirmURL := "http://pay.test/v1/payment_intents/" + intentID + "/confirm"
		if field(t, first, "status") != "requires_confirmation" || field(t, first, "confirm_url") != confirmURL {
			t.Errorf("intent = %s, want it to wait for its confirmation at %s", first.Body, confirmURL)
		}

		again := f.call("POST", "/v1/payment_intents", intentBody, "key-1")
		wantStatus(t, again, http.StatusCreated, "")
		if field(t, again, "id") != intentID {
			t.Errorf("repeat = %s, want the intent %s", again.Body, intentID)
		}
		if other := f.call("POST", "/v1/payment_intents", intentBody, "key-2"); field(t, other, "id") == intentID {
			t.Errorf("another key = %s, want another intent", other.Body)
		}
		free := `{"amount":0,"currency":"USD","reference":"payment-1"}`
		wantStatus(t, f.call("POST", "/v1/payment_intents", free, "key-1"), http.StatusUnprocessableEntity,
			"idempotency_key_reused")
		wantStatus(t, f.call("POST", "/v1/payment_intents", free, "key-3"), http.StatusCreated, "")
	})
}

// A request that makes no sense is refused with the problem that says so.
func TestProviderRefusals(t *testing.T) {
	inBubble(t, false, func(t *testing.T, f *fixture) {
		intents, confirm := "/v1/payment_intents", "/v1/payment_intents/"+f.intent(t)+"/confirm"
		negative := `{"amount":-1,"currency":"USD","reference":"payment-1"}`

		wantStatus(t, f.call("POST", intents, intentBody, ""), http.StatusBadRequest, "idempotency_key_required")
		wantStatus(t, f.call("POST", intents, `{`, "key"), http.StatusBadRequest, "malformed_json")
		wantStatus(t, f.call("POST", intents, negative, "key"), http.StatusUnprocessableEntity, "validation_failed")
		wantStatus(t, f.call("GET", intents+"/pi_unknown", "", ""), http.StatusNotFound, "intent_not_found")
		unknown := f.buyer("POST", intents+"/pi_unknown/confirm", `{"token":"tok_success"}`)
		wantStatus(t, unknown, http.StatusNotFound, "intent_not_found")
		wantStatus(t, f.buyer("POST", confirm, `{"token":"4242"}`), http.StatusUnprocessableEntity, "validation_failed")
		wantStatus(t, f.buyer("POST", confirm, `{}`), http.StatusUnprocessableEntity, "validation_failed")

		wantStatus(t, f.buyer("POST", confirm, `{"token":"tok_silent"}`), http.StatusOK, "")
		again := f.buyer("POST", confirm, `{"token":"tok_success"}`)
		wantStatus(t, again, http.StatusConflict, "intent_already_confirmed")
	})
}
