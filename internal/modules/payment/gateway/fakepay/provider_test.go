package fakepay_test

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/gateway/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpclient"
)

const (
	timeout = 200 * time.Millisecond
	intent  = `{"id":"pi_1","confirm_url":"http://pay.test/pi_1","status":"requires_confirmation"}`
)

// call is what a request to the provider must look like.
type call struct {
	method        string
	path          string
	authorization string
	key           string
	body          string
}

// ask lets use call a provider that gives the answers in turn, the last one again and again, and returns the calls the
// provider got.
func ask(t *testing.T, answers []http.HandlerFunc, use func(provider *fakepay.Provider)) (calls []call) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, call{
			method:        r.Method,
			path:          r.URL.Path,
			authorization: r.Header.Get("Authorization"),
			key:           r.Header.Get("Idempotency-Key"),
			body:          string(body),
		})
		answers[min(len(calls), len(answers))-1](w, r)
	}))
	client := httpclient.New(httpclient.Config{Timeout: timeout, Retries: 2, Backoff: time.Millisecond},
		slog.New(slog.DiscardHandler), tracenoop.NewTracerProvider(), metricnoop.NewMeterProvider(),
		propagation.TraceContext{})
	use(fakepay.NewProvider(client, server.URL+"/", config.NewSecret("api-key"), timeout))
	server.Close()
	return calls
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// CreateIntent asks for the payment's intent under the payment's ID as the idempotency key, again after a failure that
// may pass, and tells a provider that cannot answer now from one that refuses the request.
func TestProviderCreateIntent(t *testing.T) {
	hang := func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	tCases := []struct {
		name            string
		answers         []http.HandlerFunc
		wantCalls       int
		wantErr         bool
		wantUnavailable bool
	}{
		{name: "an intent", answers: []http.HandlerFunc{answer(201, intent)}, wantCalls: 1},
		{
			name:      "an intent after a failure",
			answers:   []http.HandlerFunc{answer(503, ""), answer(201, intent)},
			wantCalls: 2,
		},
		{
			name:            "a provider that stays down",
			answers:         []http.HandlerFunc{answer(503, "")},
			wantCalls:       3,
			wantErr:         true,
			wantUnavailable: true,
		},
		{
			name:            "a provider that is asked too often",
			answers:         []http.HandlerFunc{answer(429, "")},
			wantCalls:       1,
			wantErr:         true,
			wantUnavailable: true,
		},
		{
			name:            "a provider that never answers",
			answers:         []http.HandlerFunc{hang},
			wantCalls:       1,
			wantErr:         true,
			wantUnavailable: true,
		},
		{name: "a refusal", answers: []http.HandlerFunc{answer(401, "{}")}, wantCalls: 1, wantErr: true},
		{name: "an answer that is no JSON", answers: []http.HandlerFunc{answer(201, "ok")}, wantCalls: 1, wantErr: true},
		{name: "an answer without an intent", answers: []http.HandlerFunc{answer(201, "{}")}, wantCalls: 1, wantErr: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()

			var got usecase.Intent
			var err error
			calls := ask(t, tc.answers, func(provider *fakepay.Provider) {
				got, err = provider.CreateIntent(t.Context(), usecase.IntentRequest{
					PaymentID: "payment-1",
					Amount:    2250,
					Currency:  "USD",
				})
			})

			if (err != nil) != tc.wantErr || errors.Is(err, domain.ErrProviderUnavailable) != tc.wantUnavailable {
				t.Fatalf("CreateIntent = %v, want an error: %t, unavailable: %t", err, tc.wantErr, tc.wantUnavailable)
			}
			want := usecase.Intent{ID: "pi_1", ConfirmURL: "http://pay.test/pi_1"}
			if !tc.wantErr && got != want {
				t.Errorf("CreateIntent = %+v, want %+v", got, want)
			}
			if took := time.Since(start); took > 10*timeout {
				t.Errorf("CreateIntent took %v, want about %v at most", took, timeout)
			}
			if len(calls) != tc.wantCalls {
				t.Errorf("calls = %d, want %d", len(calls), tc.wantCalls)
			}
			for _, got := range calls {
				want := call{
					method:        "POST",
					path:          "/v1/payment_intents",
					authorization: "Bearer api-key",
					key:           "payment-1",
					body:          `{"amount":2250,"currency":"USD","reference":"payment-1"}`,
				}
				if got != want {
					t.Errorf("call = %+v, want %+v", got, want)
				}
			}
		})
	}
}

// Intent tells a paid and a failed intent from one that is not settled, and an intent the provider does not know from a
// provider that cannot answer now and from one that refuses the request.
func TestProviderIntent(t *testing.T) {
	intentIn := func(status, reason string) []http.HandlerFunc {
		return []http.HandlerFunc{answer(200, `{"id":"pi_1","status":"`+status+`","failure_reason":"`+reason+`"}`)}
	}
	errOther := errors.New("any other error")
	tCases := []struct {
		name    string
		answers []http.HandlerFunc
		want    usecase.IntentOutcome
		wantErr error
	}{
		{
			name:    "a paid intent",
			answers: intentIn("succeeded", ""),
			want:    usecase.IntentOutcome{Settled: true, Paid: true},
		},
		{
			name:    "a failed intent",
			answers: intentIn("failed", "card_declined"),
			want:    usecase.IntentOutcome{Settled: true, FailureReason: "card_declined"},
		},
		{name: "an intent nobody confirmed", answers: intentIn("requires_confirmation", "")},
		{name: "a status the module does not know", answers: intentIn("processing", "")},
		{name: "an unknown intent", answers: []http.HandlerFunc{answer(404, "{}")}, wantErr: domain.ErrIntentNotFound},
		{name: "a provider that is down", answers: []http.HandlerFunc{answer(503, "")}, wantErr: domain.ErrProviderUnavailable},
		{name: "a refused key", answers: []http.HandlerFunc{answer(401, "{}")}, wantErr: errOther},
		{name: "an answer that is no JSON", answers: []http.HandlerFunc{answer(200, "ok")}, wantErr: errOther},
		{name: "an answer of another intent", answers: []http.HandlerFunc{answer(200, "{}")}, wantErr: errOther},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var got usecase.IntentOutcome
			var err error
			calls := ask(t, tc.answers, func(provider *fakepay.Provider) {
				got, err = provider.Intent(t.Context(), "pi_1")
			})

			wantAny := errors.Is(tc.wantErr, errOther)
			known := errors.Is(err, domain.ErrIntentNotFound) || errors.Is(err, domain.ErrProviderUnavailable)
			if wantAny && (err == nil || known) || !wantAny && !errors.Is(err, tc.wantErr) {
				t.Errorf("Intent = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("Intent = %+v, want %+v", got, tc.want)
			}
			want := call{method: "GET", path: "/v1/payment_intents/pi_1", authorization: "Bearer api-key"}
			for _, got := range calls {
				if got != want {
					t.Errorf("call = %+v, want %+v", got, want)
				}
			}
		})
	}
}

// Refund asks for the money of an intent back under the refund's ID as the idempotency key, and tells a refund the
// provider refuses from one it cannot make now and from one it has not made yet.
func TestProviderRefund(t *testing.T) {
	refunds := func(status int, body string) []http.HandlerFunc { return []http.HandlerFunc{answer(status, body)} }
	errOther := errors.New("any other error")
	tCases := []struct {
		name    string
		answers []http.HandlerFunc
		wantErr error
	}{
		{name: "a refund", answers: refunds(201, `{"id":"re_1","status":"succeeded"}`)},
		{name: "an intent that was not paid", answers: refunds(409, "{}"), wantErr: domain.ErrRefundRefused},
		{name: "more than was paid", answers: refunds(422, "{}"), wantErr: domain.ErrRefundRefused},
		{name: "a provider that is down", answers: refunds(503, ""), wantErr: domain.ErrProviderUnavailable},
		{name: "a refund not made yet", answers: refunds(201, `{"id":"re_1","status":"pending"}`), wantErr: errOther},
		{name: "an answer without a refund", answers: refunds(201, `{"status":"succeeded"}`), wantErr: errOther},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			var err error
			calls := ask(t, tc.answers, func(provider *fakepay.Provider) {
				got, err = provider.Refund(t.Context(), usecase.RefundRequest{
					RefundID: "refund-1",
					IntentID: "pi_1",
					Amount:   2250,
				})
			})

			wantAny := errors.Is(tc.wantErr, errOther)
			known := errors.Is(err, domain.ErrRefundRefused) || errors.Is(err, domain.ErrProviderUnavailable)
			if wantAny && (err == nil || known) || !wantAny && !errors.Is(err, tc.wantErr) {
				t.Errorf("Refund = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && got != "re_1" {
				t.Errorf("Refund = %q, want re_1", got)
			}
			want := call{
				method:        "POST",
				path:          "/v1/refunds",
				authorization: "Bearer api-key",
				key:           "refund-1",
				body:          `{"intent_id":"pi_1","amount":2250}`,
			}
			for _, got := range calls {
				if got != want {
					t.Errorf("call = %+v, want %+v", got, want)
				}
			}
		})
	}
}
