package rest_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// POST /payments/webhook settles what the provider signed, answers 200 to an event it does not act on, and refuses a
// request without the provider's signature before it reads it.
func TestHandlerWebhook(t *testing.T) {
	const (
		succeeded = `{"id":"evt_1","type":"payment_intent.succeeded","intent":{"id":"pi_1","amount":2250}}`
		failed    = `{"id":"evt_1","type":"payment_intent.payment_failed",` +
			`"intent":{"id":"pi_1","failure_reason":"card_declined"}}`
	)
	settles := func(settlement usecase.Settlement, settled bool, err error) func(f *fixture) {
		return func(f *fixture) {
			f.useCases.EXPECT().SettlePayment(gomock.Any(), settlement).Return(settled, err)
		}
	}
	paid := usecase.Settlement{EventID: "evt_1", IntentID: "pi_1", Paid: true}
	declined := usecase.Settlement{EventID: "evt_1", IntentID: "pi_1", FailureReason: "card_declined"}
	tCases := []struct {
		name     string
		body     string
		unsigned bool
		mock     func(f *fixture)
		want     outcome
	}{
		{name: "a payment that was paid", body: succeeded, mock: settles(paid, true, nil), want: outcome{status: 200}},
		{name: "a payment that failed", body: failed, mock: settles(declined, true, nil), want: outcome{status: 200}},
		{name: "an event handled before", body: succeeded, mock: settles(paid, false, nil), want: outcome{status: 200}},
		{name: "an event of another type", body: `{"id":"evt_1","type":"refund.created"}`, want: outcome{status: 200}},
		{
			name: "a store failure",
			body: succeeded,
			mock: settles(paid, false, errStoreDown),
			want: outcome{status: http.StatusInternalServerError, code: "internal", logged: "10.0.0.1"},
		},
		{
			name:     "no signature",
			body:     succeeded,
			unsigned: true,
			want:     outcome{status: http.StatusUnauthorized, code: "invalid_signature"},
		},
		{name: "no JSON", body: `paid`, want: outcome{status: http.StatusBadRequest, code: "malformed_json"}},
		{
			name: "an event without an ID",
			body: `{"type":"payment_intent.succeeded"}`,
			want: outcome{status: http.StatusBadRequest, code: "malformed_json"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.mock != nil {
				tc.mock(f)
			}
			request := httptest.NewRequest(http.MethodPost, "/open/payments/webhook", strings.NewReader(tc.body))
			if !tc.unsigned {
				request.Header.Set(fakepay.SignatureHeader, fakepay.Sign([]byte(webhookSecret), baseTime, []byte(tc.body)))
			}
			recorder := httptest.NewRecorder()

			f.handler.ServeHTTP(recorder, request)

			f.check(t, recorder, tc.want)
		})
	}
}

// A webhook above the limit of its group is 413.
func TestHandlerWebhookTooLarge(t *testing.T) {
	recorder := httptest.NewRecorder()
	limited := httpserver.Chain(newFixture(t).handler, httpserver.BodyLimit(8))
	body := strings.NewReader(`{"id":"evt_1"}`)

	limited.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/open/payments/webhook", body))

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body %s", recorder.Code, recorder.Body)
	}
	checkProblem(t, recorder, outcome{code: "body_too_large"})
}
