// Package fakepay takes the payment module's payments to the fake payment provider over its HTTP API.
package fakepay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpclient"
)

// maxAnswer is the most bytes read of an answer.
const maxAnswer = 64 << 10

// Provider implements usecase.Provider over the provider's API. It is safe for concurrent use.
type Provider struct {
	client  *httpclient.Client
	url     string
	apiKey  config.Secret
	timeout time.Duration
}

var _ usecase.Provider = (*Provider)(nil)

// NewProvider returns a Provider that calls the API at url with apiKey through client. Each call gets timeout, its
// retries included.
func NewProvider(client *httpclient.Client, url string, apiKey config.Secret, timeout time.Duration) *Provider {
	return &Provider{client: client, url: strings.TrimSuffix(url, "/"), apiKey: apiKey, timeout: timeout}
}

type intentRequest struct {
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Reference string `json:"reference"`
}

type intentAnswer struct {
	ID         string `json:"id"`
	ConfirmURL string `json:"confirm_url"`
}

// CreateIntent creates the provider's intent for the payment. The payment's ID is the idempotency key, so the call can
// be sent again, by the client or after a crash, and still creates one intent. No answer in time, a 5xx and a 429 are
// domain.ErrProviderUnavailable; any other refusal is an error of its own, since the module's request or its key is
// wrong.
func (p *Provider) CreateIntent(ctx context.Context, request usecase.IntentRequest) (usecase.Intent, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	var answer intentAnswer
	err := p.post(ctx, "/v1/payment_intents", request.PaymentID, intentRequest{
		Amount:    request.Amount,
		Currency:  request.Currency,
		Reference: request.PaymentID,
	}, &answer)
	if err != nil {
		return usecase.Intent{}, errstack.Wrap(err, "create payment intent")
	}
	if answer.ID == "" || answer.ConfirmURL == "" {
		return usecase.Intent{}, errstack.Wrap(errors.New("the answer names no intent"), "create payment intent")
	}
	return usecase.Intent(answer), nil
}

// post sends body to path under the idempotency key and decodes the provider's answer into answer.
func (p *Provider) post(ctx context.Context, path, idempotencyKey string, body, answer any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url+path, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+p.apiKey.Reveal())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)

	response, err := p.client.Do(request, true)
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrProviderUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= http.StatusInternalServerError || response.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("%w: it answered %d", domain.ErrProviderUnavailable, response.StatusCode)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("the provider answered %d", response.StatusCode)
	}

	received, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrProviderUnavailable, err)
	}
	return json.Unmarshal(received, answer)
}
