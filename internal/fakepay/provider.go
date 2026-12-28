// Package fakepay is a payment provider that moves no money, for development and tests. A merchant creates a payment
// intent over its API, the buyer confirms it with one of the test tokens, and the provider tells the merchant what
// became of it with a signed webhook. It keeps everything in memory, so a restart forgets it.
//
// The service does not depend on this package: its payment module talks to the provider over HTTP, and verifies the
// signatures with code of its own.
package fakepay

import (
	"log/slog"
	"net/http"
	"sync"

	"github.com/snykk/go-rest-boilerplate/internal/platform/auth"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// The test tokens a buyer confirms an intent with.
const (
	// TokenSuccess pays the intent.
	TokenSuccess = "tok_success"
	// TokenDeclined fails it, as a card the bank declines.
	TokenDeclined = "tok_declined"
	// TokenDelayed pays it and sends the webhook after Config.WebhookDelay.
	TokenDelayed = "tok_delayed"
	// TokenSilent pays it and never sends a webhook.
	TokenSilent = "tok_silent"
)

// Provider is the payment provider: its API is Handler, and Run sends its webhooks. It is safe for concurrent use.
type Provider struct {
	config   Config
	sender   Sender
	log      *slog.Logger
	webhooks chan webhook

	mutex   sync.Mutex
	intents map[string]*intent
	refunds map[string]*refund
	created map[string]string // the ID of the intent or refund each idempotency key created
}

// New returns a Provider without intents that sends its webhooks through sender and logs to log.
func New(config Config, sender Sender, log *slog.Logger) *Provider {
	return &Provider{
		config:   config,
		sender:   sender,
		log:      log,
		webhooks: make(chan webhook, maxWebhooks),
		intents:  map[string]*intent{},
		refunds:  map[string]*refund{},
		created:  map[string]string{},
	}
}

// Handler returns the provider's API, JSON over HTTP with RFC 9457 problems:
//
//	POST /v1/payment_intents               creates an intent; needs the API key and an Idempotency-Key
//	GET  /v1/payment_intents/{id}          returns an intent; needs the API key
//	POST /v1/payment_intents/{id}/confirm  pays or fails an intent with a test token, as the buyer: needs no key
//	POST /v1/refunds                       refunds a paid intent; needs the API key and an Idempotency-Key
//	GET  /health                           answers 200
func (p *Provider) Handler() http.Handler {
	router := httpserver.NewRouter()
	router.Handle(http.MethodGet, "/health", httpserver.Health())
	router.HandleFunc(http.MethodPost, "/v1/payment_intents/{id}/confirm", p.confirmIntent)

	merchant := router.Group("/v1", auth.Authenticate(
		auth.StaticToken(p.config.APIKey.Reveal(), auth.Principal{ID: "merchant"}), "Bearer", p.log))
	merchant.HandleFunc(http.MethodPost, "/payment_intents", p.createIntent)
	merchant.HandleFunc(http.MethodGet, "/payment_intents/{id}", p.getIntent)
	merchant.HandleFunc(http.MethodPost, "/refunds", p.createRefund)
	return router.Handler()
}

// idempotencyKey returns the request's Idempotency-Key. It answers 400 and returns false when there is none.
func idempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusBadRequest,
			Code:   "idempotency_key_required",
			Detail: "the request needs an Idempotency-Key header",
		})
		return "", false
	}
	return key, true
}
