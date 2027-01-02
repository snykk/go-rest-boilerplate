//go:build integration

package app_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	platformconfig "github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// provider is the fake payment provider beside a shop. It sends its webhooks to the shop's handler and keeps them.
type provider struct {
	shop *shop
	url  string
	sent chan webhook
	// refundsDown makes every request for a refund fail with 503.
	refundsDown atomic.Bool
	// traceparent is the Traceparent header of the newest request, a string.
	traceparent atomic.Value
}

// webhook is a webhook as the provider sent it.
type webhook struct {
	body      string
	signature string
}

func (p *provider) Send(_ context.Context, _ string, body []byte, signature string) error {
	sent := webhook{body: string(body), signature: signature}
	if recorder := p.shop.webhook(sent); recorder.Code != 200 {
		return fmt.Errorf("the shop answered %d %s", recorder.Code, recorder.Body)
	}
	p.sent <- sent
	return nil
}

// startProvider runs a payment provider beside the shop, and makes the shop use it.
func (s *shop) startProvider(t *testing.T) *provider {
	t.Helper()
	server := httptest.NewUnstartedServer(nil)
	url := "http://" + server.Listener.Addr().String()
	s.config.Payment.ProviderURL = url
	s.service = newService(t, s.config, s.deps)
	s.handler = s.service.Handler()

	p := &provider{shop: s, url: url, sent: make(chan webhook, 10)}
	fake := fakepay.New(fakepay.Config{
		PublicURL:     url,
		APIKey:        platformconfig.NewSecret(providerKey),
		WebhookSecret: platformconfig.NewSecret(webhookSecret),
	}, p, slog.New(slog.DiscardHandler))
	api := fake.Handler()
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.traceparent.Store(r.Header.Get("Traceparent"))
		if r.URL.Path == "/v1/refunds" && p.refundsDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		api.ServeHTTP(w, r)
	})
	server.Start()
	t.Cleanup(server.Close)
	run(t, fake)
	return p
}

// confirm confirms the payment at the provider with the token, as the buyer, and returns the webhook that tells the
// shop.
func (p *provider) confirm(t *testing.T, payment *httptest.ResponseRecorder, token string) webhook {
	t.Helper()
	p.confirmSilently(t, payment, token)
	select {
	case sent := <-p.sent:
		return sent
	case <-time.After(10 * time.Second):
		t.Fatal("after 10s, want a webhook the shop took")
		return webhook{}
	}
}

// confirmSilently confirms the payment at the provider with the token, as the buyer, and waits for no webhook.
func (p *provider) confirmSilently(t *testing.T, payment *httptest.ResponseRecorder, token string) {
	t.Helper()
	confirmURL, _ := field(t, payment, "confirm_url").(string)
	response, err := http.Post(confirmURL, "application/json", strings.NewReader(`{"token":"`+token+`"}`))
	if err != nil {
		t.Fatalf("confirm = %v, want nil", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != 200 {
		t.Fatalf("confirm: status = %d, want 200", response.StatusCode)
	}
}

// webhook sends the shop a webhook, as the provider or as someone else would.
func (s *shop) webhook(sent webhook) *httptest.ResponseRecorder {
	return send(s.handler, "POST", "/v1/payments/webhook", sent.body, map[string]string{
		fakepay.SignatureHeader: sent.signature,
	})
}

// pay starts the payment of the customer's order with an idempotency key.
func (s *shop) pay(by customer, orderID, key string) *httptest.ResponseRecorder {
	return send(s.handler, "POST", "/v1/orders/"+orderID+"/payment", "", map[string]string{
		"Authorization":   "Bearer " + by.token,
		"Idempotency-Key": key,
	})
}

// orderMug puts a mug in ada's cart and orders it. It returns the order's ID.
func (s *shop) orderMug(t *testing.T) string {
	t.Helper()
	s.setItem(t, s.addProduct(t, "MUG-01", 1250, 7, s.staff), 1, s.ada.token)
	return s.order(t, s.ada)
}

// wantPayments fails the test unless the caller whose token it is given sees the order's payments in states, newest
// first.
func (s *shop) wantPayments(t *testing.T, token, orderID, step string, states ...string) {
	t.Helper()
	recorder := s.do("GET", "/v1/orders/"+orderID+"/payment", "", token)
	wantStatus(t, recorder, 200, step)
	items, _ := field(t, recorder, "items").([]any)
	var got []string
	for _, item := range items {
		payment, _ := item.(map[string]any)
		got = append(got, fmt.Sprint(payment["state"]))
	}
	if !slices.Equal(got, states) {
		t.Errorf("%s: payments = %v, want %v", step, got, states)
	}
}

// wantEvents fails the test unless the outbox table holds events of the types want, oldest first.
func (s *shop) wantEvents(t *testing.T, table, step string, want ...string) {
	t.Helper()
	var got []string
	err := s.deps.Pool.QueryRow(t.Context(),
		`SELECT coalesce(array_agg(type ORDER BY created_at, id), '{}') FROM `+table).Scan(&got)
	if err != nil {
		t.Fatalf("%s: select events = %v, want nil", step, err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: events = %v, want %v", step, got, want)
	}
}

// A customer pays an order at the provider, whose webhook settles the payment. An order has one payment at a time,
// whatever the idempotency key: a declined one is followed by another, and one that was paid by none. Nobody else can
// pay the order or see its payments, except staff, who see them.
func TestNewServicePayment(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	grace := s.addCustomer(t, "grace")
	orderID := s.orderMug(t)
	target := "/v1/orders/" + orderID + "/payment"
	wantProblem(t, s.do("GET", target, "", s.ada.token), 404, "not_found", "before any payment")

	started := s.pay(s.ada, orderID, "first")
	wantStatus(t, started, 201, "pay")
	if amount := field(t, started, "amount"); amount != 1250.0 || field(t, started, "state") != "processing" {
		t.Errorf("payment = %s, want it processing 1250", started.Body)
	}
	replayed, repeated := s.pay(s.ada, orderID, "first"), s.pay(s.ada, orderID, "second")
	if replayed.Header().Get("Idempotency-Replayed") != "true" || replayed.Body.String() != started.Body.String() {
		t.Errorf("repeat = %s, want the first answer %s replayed", replayed.Body, started.Body)
	}
	wantStatus(t, repeated, 201, "pay with another key")
	if repeated.Body.String() != started.Body.String() {
		t.Errorf("payment with another key = %s, want the same payment %s", repeated.Body, started.Body)
	}

	wantProblem(t, s.pay(s.ada, orderID, ""), 400, "idempotency_key_required", "pay without a key")
	wantProblem(t, s.pay(grace, orderID, "first"), 404, "not_found", "pay another's order")
	wantProblem(t, s.pay(customer{token: s.staff}, orderID, "first"), 403, "forbidden", "pay as staff")
	wantProblem(t, s.do("GET", target, "", grace.token), 404, "not_found", "read another's payments")
	wantProblem(t, s.do("GET", target, "", ""), 401, "unauthenticated", "read payments as a visitor")

	provider.confirm(t, started, fakepay.TokenDeclined)
	s.wantPayments(t, s.ada.token, orderID, "after a declined payment", "failed")
	s.wantEvents(t, "payment_outbox", "after a declined payment", "payment.failed")
	second := s.pay(s.ada, orderID, "third")
	wantStatus(t, second, 201, "pay again")
	provider.confirm(t, second, fakepay.TokenSuccess)
	for _, token := range []string{s.ada.token, s.staff} {
		s.wantPayments(t, token, orderID, "after the payment", "succeeded", "failed")
	}
	s.wantEvents(t, "payment_outbox", "after the payment", "payment.failed", "payment.succeeded")
	wantProblem(t, s.pay(s.ada, orderID, "fourth"), 409, "order_not_payable", "pay once more")

	cancelled := s.order(t, s.ada)
	wantStatus(t, s.do("POST", "/v1/orders/"+cancelled+"/cancel", "", s.ada.token), 200, "cancel an order")
	wantProblem(t, s.pay(s.ada, cancelled, "fifth"), 409, "order_not_payable", "pay a cancelled order")
}

// A webhook counts only with the provider's signature of a few minutes at most, once however often it comes, and is
// not limited as other requests of one address are. One of a payment the shop does not know is taken and logged.
func TestNewServiceWebhook(t *testing.T) {
	s := newShop(t)
	s.config.RateLimit.Public = parseLimit(t, "50/h")
	provider := s.startProvider(t)
	orderID := s.orderMug(t)
	payment := s.pay(s.ada, orderID, "first")
	wantStatus(t, payment, 201, "pay")
	intentID, _ := field(t, payment, "intent_id").(string)
	signed := func(body string, at time.Time) webhook {
		return webhook{body: body, signature: fakepay.Sign([]byte(webhookSecret), at, []byte(body))}
	}
	paid := fmt.Sprintf(`{"id":"evt_forged","type":"payment_intent.succeeded","intent":{"id":%q}}`, intentID)

	forged := signed(paid, time.Now())
	forged.signature = strings.Replace(forged.signature, "v1=", "v1=00", 1)
	for step, sent := range map[string]webhook{
		"a webhook without a signature":     {body: paid},
		"a webhook with a forged signature": forged,
		"a webhook of ten minutes ago":      signed(paid, time.Now().Add(-10*time.Minute)),
	} {
		wantProblem(t, s.webhook(sent), 401, "invalid_signature", step)
	}
	wantProblem(t, s.webhook(webhook{body: strings.Repeat(" ", 64<<10+1)}), 413, "body_too_large", "a large webhook")
	s.wantPayments(t, s.ada.token, orderID, "after the refused webhooks", "processing")
	s.wantEvents(t, "payment_outbox", "after the refused webhooks")

	sent := provider.confirm(t, payment, fakepay.TokenSuccess)
	for range 60 {
		wantStatus(t, s.webhook(sent), 200, "the webhook again")
	}
	s.wantPayments(t, s.ada.token, orderID, "after the webhook", "succeeded")
	s.wantEvents(t, "payment_outbox", "after the webhook", "payment.succeeded")

	unknown := signed(`{"id":"evt_2","type":"payment_intent.succeeded","intent":{"id":"pi_unknown"}}`, time.Now())
	wantStatus(t, s.webhook(unknown), 200, "a webhook of an unknown payment")
	if record := logRecord(s.logs.String(), "pi_unknown"); !strings.Contains(record, `"level":"WARN"`) {
		t.Errorf("record = %s, want a warning of the unknown payment", record)
	}
	s.wantEvents(t, "payment_outbox", "after an unknown payment", "payment.succeeded")
}

// While the provider cannot be reached a payment is refused with 503, and the same request later takes up the payment
// where it stopped.
func TestNewServicePaymentProviderDown(t *testing.T) {
	s := newShop(t)
	s.config.Payment.ProviderURL = "http://127.0.0.1:1"
	s.config.Payment.Call.Backoff = time.Millisecond
	s.handler = newService(t, s.config, s.deps).Handler()
	orderID := s.orderMug(t)

	wantProblem(t, s.pay(s.ada, orderID, "first"), 503, "payment_provider_unavailable", "pay with the provider down")
	s.wantPayments(t, s.ada.token, orderID, "with the provider down", "created")

	s.startProvider(t)
	wantStatus(t, s.pay(s.ada, orderID, "first"), 201, "pay with the provider back")
	s.wantPayments(t, s.ada.token, orderID, "with the provider back", "processing")
}

// Payments have a limit per customer of their own: the eleventh in a minute is refused, and a checkout is not.
func TestNewServicePaymentLimit(t *testing.T) {
	s := newShop(t)
	s.config.RateLimit.Payment = parseLimit(t, "10/min")
	s.handler = newService(t, s.config, s.deps).Handler()
	orderID := id.New()

	for range 10 {
		wantProblem(t, s.pay(s.ada, orderID, id.New()), 404, "not_found", "pay an unknown order")
	}

	wantProblem(t, s.pay(s.ada, orderID, id.New()), 429, "rate_limited", "the eleventh payment")
	wantProblem(t, s.checkout(s.ada, id.New(), ""), 409, "cart_empty", "check out")
}

// The request that opens a payment at the provider is in the trace of the customer's request.
func TestServicePaymentTrace(t *testing.T) {
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	s := newShop(t)
	provider := s.startProvider(t)
	orderID := s.orderMug(t)

	payment := send(s.handler, "POST", "/v1/orders/"+orderID+"/payment", "", map[string]string{
		"Authorization":   "Bearer " + s.ada.token,
		"Idempotency-Key": "traced",
		"Traceparent":     "00-" + traceID + "-00f067aa0ba902b7-01",
	})
	wantStatus(t, payment, 201, "pay")

	if got, _ := provider.traceparent.Load().(string); !strings.HasPrefix(got, "00-"+traceID+"-") {
		t.Errorf("traceparent at the provider = %q, want the trace %s", got, traceID)
	}
}
