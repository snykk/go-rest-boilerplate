package usecase

import (
	"log/slog"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/domain"
)

// PaymentView is a payment as the use cases return it. Amount is in the minor unit of Currency.
type PaymentView struct {
	ID            string
	OrderID       string
	State         domain.State
	Amount        int64
	Currency      string
	IntentID      string
	ConfirmURL    string
	FailureReason string
	CreatedAt     time.Time
	// Refund is nil when no money of the payment is to go back.
	Refund *RefundView
}

// RefundView is the refund of a payment as the use cases return it. Amount is in the minor unit of the payment's
// currency.
type RefundView struct {
	ID        string
	State     domain.RefundState
	Amount    int64
	CreatedAt time.Time
}

// Caller is who asks for payments: a customer, who sees only their own, or staff, who see everyone's.
type Caller struct {
	AccountID string
	Staff     bool
}

// PaymentDeps are the ports a PaymentUsecase works with.
type PaymentDeps struct {
	Payments PaymentRepository
	Refunds  RefundRepository
	Unit     UnitOfWork
	Orders   Orders
	Provider Provider
	Clock    Clock
	IDs      IDGenerator
	Log      *slog.Logger
	// ReconcileAfter is how long the provider has to say what became of a payment before it is asked.
	ReconcileAfter time.Duration
}

// PaymentUsecase runs the use cases on payments. It is safe for concurrent use when its ports are.
type PaymentUsecase struct {
	deps PaymentDeps
}

// NewPaymentUsecase returns a PaymentUsecase working with deps.
func NewPaymentUsecase(deps PaymentDeps) *PaymentUsecase {
	return &PaymentUsecase{deps: deps}
}

func viewOf(payment *domain.Payment) PaymentView {
	stored := payment.Stored()
	return PaymentView{
		ID:            stored.ID,
		OrderID:       stored.OrderID,
		State:         stored.State,
		Amount:        stored.Amount,
		Currency:      stored.Currency,
		IntentID:      stored.IntentID,
		ConfirmURL:    stored.ConfirmURL,
		FailureReason: stored.FailureReason,
		CreatedAt:     stored.CreatedAt,
	}
}
