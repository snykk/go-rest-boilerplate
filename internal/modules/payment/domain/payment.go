// Package domain holds the payments of the store's orders and the rules they keep, whatever stores or serves them.
package domain

import "time"

// State is where a payment stands.
type State string

// The states of a payment. A created one is not known to the provider yet; a processing one waits for the buyer to
// confirm it there. A succeeded and a failed one are final.
const (
	StateCreated    State = "created"
	StateProcessing State = "processing"
	StateSucceeded  State = "succeeded"
	StateFailed     State = "failed"
)

// Payment is an attempt to pay an order at the payment provider. Its state changes only through its methods.
type Payment struct {
	stored PaymentStored
}

// PaymentStored is the state of a payment as a store keeps it. Amount is in the minor unit of Currency.
type PaymentStored struct {
	ID        string
	OrderID   string
	AccountID string
	Amount    int64
	Currency  string
	State     State
	// IntentID is the provider's name for the payment, and ConfirmURL where the buyer confirms it there. Both are empty
	// while the payment is created.
	IntentID   string
	ConfirmURL string
	// FailureReason is the provider's reason for a payment that failed.
	FailureReason string
	CreatedAt     time.Time
	// CheckAt is when the provider is asked next what became of a processing payment.
	CheckAt time.Time
}

// Draft is what a new payment is made of.
type Draft struct {
	ID        string
	OrderID   string
	AccountID string
	Amount    int64
	Currency  string
}

// NewPayment returns the payment of draft, created at now.
func NewPayment(draft Draft, now time.Time) *Payment {
	return &Payment{stored: PaymentStored{
		ID:        draft.ID,
		OrderID:   draft.OrderID,
		AccountID: draft.AccountID,
		Amount:    draft.Amount,
		Currency:  draft.Currency,
		State:     StateCreated,
		CreatedAt: now,
		CheckAt:   now,
	}}
}

// RestorePayment returns the payment a store kept as stored.
func RestorePayment(stored PaymentStored) *Payment {
	return &Payment{stored: stored}
}

// Stored returns the state to store.
func (p *Payment) Stored() PaymentStored { return p.stored }

// Process records the provider's intent for a created payment, which the buyer can confirm from now on, and that the
// provider is asked about it at checkAt unless it says before then what became of it. Again with the same intent it
// changes nothing; any other payment is ErrInvalidTransition.
func (p *Payment) Process(intentID, confirmURL string, checkAt time.Time) error {
	if p.stored.State == StateProcessing && p.stored.IntentID == intentID {
		return nil
	}
	if p.stored.State != StateCreated {
		return ErrInvalidTransition
	}
	p.stored.State, p.stored.IntentID, p.stored.ConfirmURL = StateProcessing, intentID, confirmURL
	p.stored.CheckAt = checkAt
	return nil
}

// Postpone puts the next question about a processing payment, asked about at now, off by a quarter of the payment's
// age, and by after at least, so one nobody ever confirms is asked about ever more rarely. It returns
// ErrInvalidTransition for a payment in any other state.
func (p *Payment) Postpone(now time.Time, after time.Duration) error {
	if p.stored.State != StateProcessing {
		return ErrInvalidTransition
	}
	p.stored.CheckAt = now.Add(max(after, now.Sub(p.stored.CreatedAt)/4))
	return nil
}

// Succeed settles a processing payment as paid, or returns ErrInvalidTransition.
func (p *Payment) Succeed() error {
	return p.settle(StateSucceeded, "")
}

// Fail settles a processing payment as failed for the provider's reason, or returns ErrInvalidTransition.
func (p *Payment) Fail(reason string) error {
	return p.settle(StateFailed, reason)
}

// Refund returns a pending refund with the given ID of amount of the payment, asked for at now for reason. It returns
// ErrNotRefundable unless the payment succeeded and amount is neither negative nor more than it.
func (p *Payment) Refund(id string, amount int64, reason string, now time.Time) (*Refund, error) {
	if p.stored.State != StateSucceeded || amount < 0 || amount > p.stored.Amount {
		return nil, ErrNotRefundable
	}
	return &Refund{stored: RefundStored{
		ID:        id,
		PaymentID: p.stored.ID,
		Amount:    amount,
		Currency:  p.stored.Currency,
		Reason:    reason,
		State:     RefundPending,
		CreatedAt: now,
	}}, nil
}

func (p *Payment) settle(state State, failureReason string) error {
	if p.stored.State != StateProcessing {
		return ErrInvalidTransition
	}
	p.stored.State, p.stored.FailureReason = state, failureReason
	return nil
}
