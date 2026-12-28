package fakepay

import (
	"errors"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/validate"
)

// The statuses of an intent. A succeeded or failed one never changes again.
const (
	statusPending   = "requires_confirmation"
	statusSucceeded = "succeeded"
	statusFailed    = "failed"
)

// intent is a payment as the API and the webhooks show it. Amounts are in the minor unit of Currency.
type intent struct {
	ID       string `json:"id"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	// Reference is the merchant's own name for the payment.
	Reference string `json:"reference"`
	Status    string `json:"status"`
	// FailureReason says why a failed intent failed.
	FailureReason string `json:"failure_reason,omitempty"`
	Refunded      int64  `json:"refunded"`
	// ConfirmURL is where the buyer confirms the intent.
	ConfirmURL string `json:"confirm_url"`
}

// intentRequest is the body of POST /v1/payment_intents.
type intentRequest struct {
	Amount    int64  `json:"amount" validate:"min=0"`
	Currency  string `json:"currency" validate:"required,len=3"`
	Reference string `json:"reference" validate:"required"`
}

// confirmRequest is the body of POST /v1/payment_intents/{id}/confirm.
type confirmRequest struct {
	Token string `json:"token" validate:"required"`
}

// createIntent answers 201 with a new intent, or with the one the same idempotency key created before. That key sent
// again with another body is 422.
func (p *Provider) createIntent(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var body intentRequest
	if !p.decode(w, r, &body) {
		return
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()
	if intentID, ok := p.created["intent:"+key]; ok {
		created := p.intents[intentID]
		if body != (intentRequest{Amount: created.Amount, Currency: created.Currency, Reference: created.Reference}) {
			writeKeyReused(w, r)
			return
		}
		httpserver.WriteJSON(w, http.StatusCreated, created)
		return
	}

	intentID := "pi_" + id.New()
	created := &intent{
		ID:         intentID,
		Amount:     body.Amount,
		Currency:   body.Currency,
		Reference:  body.Reference,
		Status:     statusPending,
		ConfirmURL: p.config.PublicURL + "/v1/payment_intents/" + intentID + "/confirm",
	}
	p.intents[intentID], p.created["intent:"+key] = created, intentID
	httpserver.WriteJSON(w, http.StatusCreated, created)
}

// getIntent answers with an intent, or 404.
func (p *Provider) getIntent(w http.ResponseWriter, r *http.Request) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	found, ok := p.intents[r.PathValue("id")]
	if !ok {
		writeIntentNotFound(w, r)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, found)
}

// confirmIntent pays or fails an intent as its test token says, answers with it, and queues the webhook that tells the
// merchant. An unknown token is 422, and an intent confirmed before 409.
func (p *Provider) confirmIntent(w http.ResponseWriter, r *http.Request) {
	var body confirmRequest
	if !p.decode(w, r, &body) {
		return
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()
	confirmed, ok := p.intents[r.PathValue("id")]
	if !ok {
		writeIntentNotFound(w, r)
		return
	}
	if confirmed.Status != statusPending {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusConflict,
			Code:   "intent_already_confirmed",
			Detail: "the payment intent was already confirmed",
		})
		return
	}
	switch body.Token {
	case TokenSuccess, TokenDelayed, TokenSilent:
		confirmed.Status = statusSucceeded
	case TokenDeclined:
		confirmed.Status, confirmed.FailureReason = statusFailed, "card_declined"
	default:
		httpserver.WriteProblem(w, r, httpserver.ValidationProblem(validate.Errors{{
			Field:   "token",
			Rule:    "token",
			Message: "must be tok_success, tok_declined, tok_delayed or tok_silent",
		}}))
		return
	}

	if body.Token != TokenSilent {
		p.announce(*confirmed, body.Token == TokenDelayed)
	}
	httpserver.WriteJSON(w, http.StatusOK, confirmed)
}

// decode reads the request body into body and checks its validate tags. When the body is malformed or invalid, it
// answers with the problem and returns false.
func (p *Provider) decode(w http.ResponseWriter, r *http.Request, body any) bool {
	if problem := httpserver.DecodeJSON(r, body); problem != nil {
		httpserver.WriteProblem(w, r, *problem)
		return false
	}
	if fields, ok := errors.AsType[validate.Errors](validate.Struct(body)); ok {
		httpserver.WriteProblem(w, r, httpserver.ValidationProblem(fields))
		return false
	}
	return true
}

func writeIntentNotFound(w http.ResponseWriter, r *http.Request) {
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusNotFound,
		Code:   "intent_not_found",
		Detail: "no payment intent has this ID",
	})
}

func writeKeyReused(w http.ResponseWriter, r *http.Request) {
	httpserver.WriteProblem(w, r, httpserver.Problem{
		Status: http.StatusUnprocessableEntity,
		Code:   "idempotency_key_reused",
		Detail: "the idempotency key was used for another request",
	})
}
