package fakepay_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

const (
	webhookURL    = "http://merchant.test/webhook"
	webhookSecret = "webhook-secret"
	webhookDelay  = time.Minute
	intentBody    = `{"amount":2250,"currency":"USD","reference":"payment-1"}`
)

// sent is one webhook as the merchant received it.
type sent struct {
	at        time.Time
	url       string
	body      string
	signature string
}

// recorder is a Sender that keeps what it is given and refuses the first refusals of it.
type recorder struct {
	mutex    sync.Mutex
	refusals int
	webhooks []sent
}

func (r *recorder) Send(_ context.Context, url string, body []byte, signature string) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.webhooks = append(r.webhooks, sent{at: time.Now(), url: url, body: string(body), signature: signature})
	if len(r.webhooks) <= r.refusals {
		return errors.New("webhook answered 500")
	}
	return nil
}

// fixture is a running provider whose webhooks go to merchant. It lives in a synctest bubble, so its time is virtual.
type fixture struct {
	merchant *recorder
	handler  http.Handler
}

// inBubble runs test with a provider that sends duplicate webhooks when it is told to, and stops the provider after it.
func inBubble(t *testing.T, duplicates bool, test func(t *testing.T, f *fixture)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		merchant := &recorder{}
		provider := fakepay.New(fakepay.Config{
			PublicURL:         "http://pay.test",
			APIKey:            config.NewSecret("api-key"),
			WebhookURL:        webhookURL,
			WebhookSecret:     config.NewSecret(webhookSecret),
			WebhookDelay:      webhookDelay,
			DuplicateWebhooks: duplicates,
		}, merchant, slog.New(slog.DiscardHandler))
		ctx, cancel := context.WithCancel(t.Context())
		stopped := make(chan error, 1)
		go func() { stopped <- provider.Run(ctx) }()

		test(t, &fixture{merchant: merchant, handler: provider.Handler()})

		cancel()
		if err := <-stopped; err != nil {
			t.Errorf("Run = %v, want nil", err)
		}
	})
}

// call sends a request with the API key and an idempotency key, none when it is empty.
func (f *fixture) call(method, target, body, key string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer api-key")
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	return recorder
}

// buyer sends a request as the buyer does, without the API key.
func (f *fixture) buyer(method, target, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, httptest.NewRequest(method, target, strings.NewReader(body)))
	return recorder
}

// intent creates an intent of intentBody and returns its ID.
func (f *fixture) intent(t *testing.T) string {
	t.Helper()
	recorder := f.call("POST", "/v1/payment_intents", intentBody, t.Name())
	wantStatus(t, recorder, http.StatusCreated, "")
	return field(t, recorder, "id").(string)
}

// confirm confirms the intent with the token, as the buyer, and fails the test when it is refused.
func (f *fixture) confirm(t *testing.T, intentID, token string) {
	t.Helper()
	recorder := f.buyer("POST", "/v1/payment_intents/"+intentID+"/confirm", `{"token":"`+token+`"}`)
	wantStatus(t, recorder, http.StatusOK, "")
}

// wantStatus fails the test unless the response has status and, for a problem, code.
func wantStatus(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d; body %s", recorder.Code, status, recorder.Body)
	}
	if code != "" && field(t, recorder, "code") != code {
		t.Errorf("body = %s, want the problem %s", recorder.Body, code)
	}
}

func field(t *testing.T, recorder *httptest.ResponseRecorder, key string) any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("body %s is not JSON: %v", recorder.Body, err)
	}
	return decoded[key]
}
