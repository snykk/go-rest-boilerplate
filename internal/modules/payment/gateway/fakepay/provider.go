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
	"net/url"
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

type refundRequest struct {
	IntentID string `json:"intent_id"`
	Amount   int64  `json:"amount"`
}

// The statuses of an intent the provider has settled; a refund it made has the first as well.
const (
	statusSucceeded = "succeeded"
	statusFailed    = "failed"
)

type intentAnswer struct {
	ID         string `json:"id"`
	ConfirmURL string `json:"confirm_url"`
}

type outcomeAnswer struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason"`
}

type refundAnswer struct {
	ID     string `json:"id"`
	Status string `json:"status"`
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

// Intent asks the provider what became of the intent. An intent it does not know is domain.ErrIntentNotFound; the other
// failures are those of CreateIntent.
func (p *Provider) Intent(ctx context.Context, intentID string) (usecase.IntentOutcome, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	var answer outcomeAnswer
	err := p.get(ctx, "/v1/payment_intents/"+url.PathEscape(intentID), &answer)
	if refused, ok := errors.AsType[*refusalError](err); ok && refused.status == http.StatusNotFound {
		return usecase.IntentOutcome{}, domain.ErrIntentNotFound
	}
	if err != nil {
		return usecase.IntentOutcome{}, errstack.Wrap(err, "get payment intent")
	}
	if answer.ID != intentID {
		return usecase.IntentOutcome{}, errstack.Wrap(errors.New("the answer is of another intent"), "get payment intent")
	}
	return usecase.IntentOutcome{
		Settled:       answer.Status == statusSucceeded || answer.Status == statusFailed,
		Paid:          answer.Status == statusSucceeded,
		FailureReason: answer.FailureReason,
	}, nil
}

// Refund gives money of the intent back. The refund's ID is the idempotency key, so the call can be sent again, by the
// client or for an event delivered again, and still gives it back once. A refund the provider refuses is
// domain.ErrRefundRefused, and one it has not made yet an error of its own; the other failures are those of CreateIntent.
func (p *Provider) Refund(ctx context.Context, request usecase.RefundRequest) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	var answer refundAnswer
	err := p.post(ctx, "/v1/refunds", request.RefundID, refundRequest{
		IntentID: request.IntentID,
		Amount:   request.Amount,
	}, &answer)
	if refused, ok := errors.AsType[*refusalError](err); ok {
		err = fmt.Errorf("%w: %w", domain.ErrRefundRefused, refused)
	}
	if err != nil {
		return "", errstack.Wrap(err, "refund payment intent")
	}
	if answer.ID == "" || answer.Status != statusSucceeded {
		return "", errstack.Wrap(fmt.Errorf("the refund is %q", answer.Status), "refund payment intent")
	}
	return answer.ID, nil
}

// refusalError reports a request the provider answered with a status that sending it again does not change.
type refusalError struct {
	status int
}

func (e *refusalError) Error() string { return fmt.Sprintf("the provider answered %d", e.status) }

// get asks for path and decodes the provider's answer into answer.
func (p *Provider) get(ctx context.Context, path string, answer any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url+path, nil)
	if err != nil {
		return err
	}
	return p.do(request, answer)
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
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	return p.do(request, answer)
}

// do sends request, which may be sent again, and decodes the provider's answer into answer. A provider that does not
// answer or cannot now is domain.ErrProviderUnavailable, and any other refusal a *refusalError.
func (p *Provider) do(request *http.Request, answer any) error {
	request.Header.Set("Authorization", "Bearer "+p.apiKey.Reveal())
	response, err := p.client.Do(request, true)
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrProviderUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode >= http.StatusInternalServerError || response.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("%w: it answered %d", domain.ErrProviderUnavailable, response.StatusCode)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return &refusalError{status: response.StatusCode}
	}

	received, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrProviderUnavailable, err)
	}
	return json.Unmarshal(received, answer)
}
