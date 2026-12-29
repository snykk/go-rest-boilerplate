package fakepay

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// refund is money given back from a paid intent.
type refund struct {
	ID       string `json:"id"`
	IntentID string `json:"intent_id"`
	Amount   int64  `json:"amount"`
	Status   string `json:"status"`
}

// refundRequest is the body of POST /v1/refunds.
type refundRequest struct {
	IntentID string `json:"intent_id" validate:"required"`
	Amount   int64  `json:"amount" validate:"min=0"`
}

// createRefund answers 201 with a refund, which succeeds at once, or with the one the same idempotency key created
// before. That key sent again with another body is 422, as is an amount above what is left of the intent; an intent
// that was not paid is 409.
func (p *Provider) createRefund(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var body refundRequest
	if !p.decode(w, r, &body) {
		return
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()
	if refundID, ok := p.created["refund:"+key]; ok {
		created := p.refunds[refundID]
		if body != (refundRequest{IntentID: created.IntentID, Amount: created.Amount}) {
			writeKeyReused(w, r)
			return
		}
		httpserver.WriteJSON(w, http.StatusCreated, created)
		return
	}

	paid, ok := p.intents[body.IntentID]
	if !ok {
		writeIntentNotFound(w, r)
		return
	}
	if paid.Status != statusSucceeded {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusConflict,
			Code:   "intent_not_paid",
			Detail: "only a payment intent that succeeded can be refunded",
		})
		return
	}
	if body.Amount > paid.Amount-paid.Refunded {
		httpserver.WriteProblem(w, r, httpserver.Problem{
			Status: http.StatusUnprocessableEntity,
			Code:   "refund_too_large",
			Detail: "the amount is more than what is left to refund",
		})
		return
	}

	created := &refund{ID: "re_" + id.New(), IntentID: paid.ID, Amount: body.Amount, Status: statusSucceeded}
	paid.Refunded += body.Amount
	p.refunds[created.ID], p.created["refund:"+key] = created, created.ID
	httpserver.WriteJSON(w, http.StatusCreated, created)
}
