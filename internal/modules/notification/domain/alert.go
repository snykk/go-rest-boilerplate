package domain

import "time"

// maxAlertAge is how long after a product became available its customers are still told.
const maxAlertAge = 24 * time.Hour

// Alert is the wish of a customer to hear, once, that a product is available again.
type Alert struct {
	AccountID string
	ProductID string
	CreatedAt time.Time
	// AvailableAt is when the product became available, which makes the alert due. It is zero until then.
	AvailableAt time.Time
}

// Outdated reports whether the product became available more than 24 hours before now, which is no news any more.
func (a Alert) Outdated(now time.Time) bool {
	return now.Sub(a.AvailableAt) > maxAlertAge
}
