package rest

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/usecase"
)

// paymentResponse is a payment of an order. The amount is in the minor unit of the currency.
type paymentResponse struct {
	ID      string `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c60"`
	OrderID string `json:"order_id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c50"`
	// State is processing while the payment waits for the buyer.
	State    domain.State `json:"state" swaggertype:"string" enums:"created,processing,succeeded,failed"`
	Amount   int64        `json:"amount" example:"2250"`
	Currency string       `json:"currency" example:"USD"`
	// IntentID is the provider's name for the payment; absent while the payment is created.
	IntentID string `json:"intent_id,omitempty" example:"pi_0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c61"`
	// ConfirmURL is where the buyer confirms a processing payment at the provider; absent while it is created.
	ConfirmURL string `json:"confirm_url,omitempty" example:"http://localhost:8090/v1/payment_intents/pi_0193f0a2/confirm"`
	// FailureReason is the provider's reason for a failed payment.
	FailureReason string    `json:"failure_reason,omitempty" example:"card_declined"`
	CreatedAt     time.Time `json:"created_at"`
	// Refund is the payment's money going back; absent unless it is to.
	Refund *refundResponse `json:"refund,omitempty"`
} // @name Payment

// refundResponse is the refund of a payment. The amount is in the minor unit of the payment's currency.
type refundResponse struct {
	ID string `json:"id" example:"0193f0a2-6c1e-7b3d-9a52-3f0f6a1d2c70"`
	// State is failed when the refund was given up, until staff have it tried again.
	State     domain.RefundState `json:"state" swaggertype:"string" enums:"pending,succeeded,failed"`
	Amount    int64              `json:"amount" example:"2250"`
	CreatedAt time.Time          `json:"created_at"`
} // @name Refund

// paymentListResponse is every payment of an order.
type paymentListResponse struct {
	// Items are newest first.
	Items []paymentResponse `json:"items"`
} // @name PaymentList

func toPaymentResponse(view usecase.PaymentView) paymentResponse {
	response := paymentResponse{
		ID:            view.ID,
		OrderID:       view.OrderID,
		State:         view.State,
		Amount:        view.Amount,
		Currency:      view.Currency,
		IntentID:      view.IntentID,
		ConfirmURL:    view.ConfirmURL,
		FailureReason: view.FailureReason,
		CreatedAt:     view.CreatedAt,
	}
	if view.Refund != nil {
		response.Refund = &refundResponse{
			ID:        view.Refund.ID,
			State:     view.Refund.State,
			Amount:    view.Refund.Amount,
			CreatedAt: view.Refund.CreatedAt,
		}
	}
	return response
}

func toPaymentListResponse(views []usecase.PaymentView) paymentListResponse {
	response := paymentListResponse{Items: make([]paymentResponse, len(views))}
	for i, view := range views {
		response.Items[i] = toPaymentResponse(view)
	}
	return response
}
