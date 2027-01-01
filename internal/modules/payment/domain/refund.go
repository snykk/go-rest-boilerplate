package domain

import "time"

// RefundState is where a refund stands.
type RefundState string

// The states of a refund. A pending one is still to be made at the provider. A failed one was given up, but succeeds when
// it is tried again and the provider makes it. A succeeded one is final.
const (
	RefundPending   RefundState = "pending"
	RefundSucceeded RefundState = "succeeded"
	RefundFailed    RefundState = "failed"
)

// Refund is money of a payment that goes back to the buyer. Its state changes only through its methods.
type Refund struct {
	stored RefundStored
}

// RefundStored is the state of a refund as a store keeps it. Amount is in the minor unit of Currency.
type RefundStored struct {
	ID        string
	PaymentID string
	Amount    int64
	Currency  string
	// Reason is why the money goes back.
	Reason string
	State  RefundState
	// ProviderID is the provider's name for the refund; empty until it succeeds.
	ProviderID string
	// FailureReason is why a failed refund was given up.
	FailureReason string
	CreatedAt     time.Time
}

// RestoreRefund returns the refund a store kept as stored.
func RestoreRefund(stored RefundStored) *Refund {
	return &Refund{stored: stored}
}

// Stored returns the state to store.
func (r *Refund) Stored() RefundStored { return r.stored }

// Succeed records that the provider made the refund, which it names providerID, whether it was given up before or not. It
// returns ErrInvalidTransition for one that succeeded already.
func (r *Refund) Succeed(providerID string) error {
	if r.stored.State == RefundSucceeded {
		return ErrInvalidTransition
	}
	r.stored.State, r.stored.ProviderID, r.stored.FailureReason = RefundSucceeded, providerID, ""
	return nil
}

// Fail gives a pending refund up for reason, or returns ErrInvalidTransition.
func (r *Refund) Fail(reason string) error {
	if r.stored.State != RefundPending {
		return ErrInvalidTransition
	}
	r.stored.State, r.stored.FailureReason = RefundFailed, reason
	return nil
}
