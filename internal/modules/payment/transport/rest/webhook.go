package rest

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
)

// The types of the provider's webhooks the module acts on.
const (
	webhookSucceeded = "payment_intent.succeeded"
	webhookFailed    = "payment_intent.payment_failed"
)

// webhookRequest is the part of a webhook's body the module reads.
type webhookRequest struct {
	ID     string        `json:"id" example:"evt_0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c62"`
	Type   string        `json:"type" enums:"payment_intent.succeeded,payment_intent.payment_failed"`
	Intent webhookIntent `json:"intent"`
} // @name PaymentWebhook

// webhookIntent is the payment intent a webhook is about.
type webhookIntent struct {
	ID            string `json:"id" example:"pi_0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c61"`
	FailureReason string `json:"failure_reason" example:"card_declined"`
} // @name PaymentWebhookIntent

// webhook takes the provider's word on what became of a payment. It answers 200 to every webhook with a valid signature
// that it could handle, those that change nothing included, so the provider stops sending it; any other answer makes
// the provider send it again.
//
//	@Summary		Take a webhook of the payment provider
//	@Description	For the payment provider only. The signature is the HMAC-SHA256, under the shared secret, of the time in t, a dot and the body.
//	@Tags			payment
//	@Accept			json
//	@Param			Fakepay-Signature	header	string			true	"t=<unix seconds>,v1=<hex>"
//	@Param			webhook				body	webhookRequest	true	"What happened to a payment intent"
//	@Success		200
//	@Failure		400	{object}	httpserver.Problem	"malformed_json"
//	@Failure		401	{object}	httpserver.Problem	"invalid_signature"
//	@Failure		413	{object}	httpserver.Problem	"body_too_large"
//	@Router			/payments/webhook [post]
func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if errors.As(err, new(*http.MaxBytesError)) {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusRequestEntityTooLarge,
			Code:   "body_too_large",
			Detail: "request body is too large",
		})
		return
	}
	if err != nil || !h.verifier.Verify(r.Header.Get(signatureHeader), body) {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusUnauthorized,
			Code:   "invalid_signature",
			Detail: "the webhook's signature is missing, wrong or too old",
		})
		return
	}
	var event webhookRequest
	if err := json.Unmarshal(body, &event); err != nil || event.ID == "" {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusBadRequest,
			Code:   "malformed_json",
			Detail: "request body must be one JSON object with the documented fields",
		})
		return
	}

	if event.Type == webhookSucceeded || event.Type == webhookFailed {
		_, err := h.useCases.SettlePayment(r.Context(), usecase.Settlement{
			EventID:       event.ID,
			IntentID:      event.Intent.ID,
			Paid:          event.Type == webhookSucceeded,
			FailureReason: event.Intent.FailureReason,
		})
		if err != nil {
			h.fail(w, r, err)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}
