// Package domain holds the vouchers of the store and the uses of them that orders hold, with the rules they keep,
// whatever stores or serves them.
package domain

import (
	"regexp"
	"strings"
	"time"
)

const (
	maxFixedValue = 1_000_000_000_000
	maxQuota      = 1_000_000
)

var codePattern = regexp.MustCompile(`^[A-Z0-9-]{1,32}$`)

// Kind is how a voucher's value is read.
type Kind string

// The kinds of voucher: a percentage of the subtotal, or an amount in the minor unit of the store's currency.
const (
	KindPercent Kind = "percent"
	KindFixed   Kind = "fixed"
)

// Terms are the parts of a voucher that staff write. They never change once the voucher exists.
type Terms struct {
	Code  string
	Kind  Kind
	Value int64
	// MinSubtotal is the lowest subtotal the voucher applies to.
	MinSubtotal int64
	// MaxDiscount is the most a percent voucher takes off, or 0 for no maximum.
	MaxDiscount int64
	// ValidFrom is the first moment the voucher applies, and ValidUntil the first after it at which it does not.
	ValidFrom  time.Time
	ValidUntil time.Time
	// Quota is how many orders may use the voucher, and PerAccount how many of one account.
	Quota      int
	PerAccount int
}

// Use counts the uses of a voucher: those held by orders that are not paid yet, and those of paid orders.
type Use struct {
	Held     int
	Redeemed int
}

// Voucher is a voucher with its use. Its state changes only through its methods.
type Voucher struct {
	id        string
	terms     Terms
	use       Use
	createdAt time.Time
}

// VoucherStored is the state of a voucher as a store keeps it.
type VoucherStored struct {
	ID        string
	Terms     Terms
	Use       Use
	CreatedAt time.Time
}

// NewVoucher returns an unused voucher created at now, with its code trimmed and in upper case, and its window in UTC
// to the microsecond. It returns the error of the first term that breaks its rule: ErrInvalidCode, ErrInvalidKind,
// ErrInvalidValue, ErrInvalidMinSubtotal, ErrInvalidMaxDiscount, ErrInvalidWindow, ErrInvalidQuota or
// ErrInvalidPerAccount.
func NewVoucher(id string, terms Terms, now time.Time) (*Voucher, error) {
	terms.Code = NormalizeCode(terms.Code)
	terms.ValidFrom = terms.ValidFrom.UTC().Truncate(time.Microsecond)
	terms.ValidUntil = terms.ValidUntil.UTC().Truncate(time.Microsecond)
	if err := terms.check(); err != nil {
		return nil, err
	}
	return &Voucher{id: id, terms: terms, createdAt: now}, nil
}

// NormalizeCode returns code as the store writes it: trimmed and in upper case.
func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func (t Terms) check() error {
	maxValue := int64(maxFixedValue)
	if t.Kind == KindPercent {
		maxValue = 100
	}
	switch {
	case !codePattern.MatchString(t.Code):
		return ErrInvalidCode
	case t.Kind != KindPercent && t.Kind != KindFixed:
		return ErrInvalidKind
	case t.Value < 1 || t.Value > maxValue:
		return ErrInvalidValue
	case t.MinSubtotal < 0:
		return ErrInvalidMinSubtotal
	case t.MaxDiscount < 0, t.MaxDiscount > 0 && t.Kind != KindPercent:
		return ErrInvalidMaxDiscount
	case !t.ValidUntil.After(t.ValidFrom):
		return ErrInvalidWindow
	case t.Quota < 1 || t.Quota > maxQuota:
		return ErrInvalidQuota
	case t.PerAccount < 1 || t.PerAccount > t.Quota:
		return ErrInvalidPerAccount
	}
	return nil
}

// RestoreVoucher returns the voucher a store kept as stored. It is for gateways that load stored vouchers, not a way to
// create one: it does not check the rules again.
func RestoreVoucher(stored VoucherStored) *Voucher {
	return &Voucher{id: stored.ID, terms: stored.Terms, use: stored.Use, createdAt: stored.CreatedAt}
}

// Stored returns the voucher's state as a store keeps it, for a gateway that saves the voucher.
func (v *Voucher) Stored() VoucherStored {
	return VoucherStored{ID: v.id, Terms: v.terms, Use: v.use, CreatedAt: v.createdAt}
}

// ID returns the voucher's identifier.
func (v *Voucher) ID() string { return v.id }

// Terms returns the terms of the voucher.
func (v *Voucher) Terms() Terms { return v.terms }

// Use returns the uses of the voucher.
func (v *Voucher) Use() Use { return v.use }

// CreatedAt returns when the voucher was created.
func (v *Voucher) CreatedAt() time.Time { return v.createdAt }

// Quote returns what the voucher takes off subtotal at now for an account that has used it accountUses times: the
// percentage, rounded down and up to the maximum, or the amount, and never more than subtotal. It returns
// ErrNotApplicable outside the window or under the minimum subtotal, ErrAccountLimit when the account may not use it
// again, and ErrExhausted when no use is left.
func (v *Voucher) Quote(accountUses int, subtotal int64, now time.Time) (int64, error) {
	switch {
	case now.Before(v.terms.ValidFrom), !now.Before(v.terms.ValidUntil), subtotal < v.terms.MinSubtotal:
		return 0, ErrNotApplicable
	case accountUses >= v.terms.PerAccount:
		return 0, ErrAccountLimit
	case v.use.Held+v.use.Redeemed >= v.terms.Quota:
		return 0, ErrExhausted
	}

	discount := v.terms.Value
	if v.terms.Kind == KindPercent {
		discount = subtotal * v.terms.Value / 100
		if v.terms.MaxDiscount > 0 {
			discount = min(discount, v.terms.MaxDiscount)
		}
	}
	return min(discount, subtotal), nil
}
