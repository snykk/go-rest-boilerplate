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

// createIntent asks a provider that gives the answers in turn, the last one again and again, for the intent of
// payment-1. It returns the calls the provider got.
func createIntent(t *testing.T, answers ...http.HandlerFunc) (created usecase.Intent, calls []call, err error) {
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
		slog.New(slog.DiscardHandler), tracenoop.NewTracerProvider(), metricnoop.NewMeterProvider())
	provider := fakepay.NewProvider(client, server.URL+"/", config.NewSecret("api-key"), timeout)

	created, err = provider.CreateIntent(t.Context(), usecase.IntentRequest{
		PaymentID: "payment-1",
		Amount:    2250,
		Currency:  "USD",
	})
	server.Close()
	return created, calls, err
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

			got, calls, err := createIntent(t, tc.answers...)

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
