package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

var baseTime = time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)

// termsWith are the terms of WELCOME10, 10% off for a day from baseTime, with one change made.
func termsWith(change func(terms *domain.Terms)) domain.Terms {
	terms := domain.Terms{
		Code:       "WELCOME10",
		Kind:       domain.KindPercent,
		Value:      10,
		ValidFrom:  baseTime,
		ValidUntil: baseTime.Add(24 * time.Hour),
		Quota:      100,
		PerAccount: 1,
	}
	change(&terms)
	return terms
}

// NewVoucher writes the code in upper case and refuses each term that breaks its rule.
func TestNewVoucher(t *testing.T) {
	tCases := []struct {
		name     string
		change   func(terms *domain.Terms)
		wantCode string
		wantErr  error
	}{
		{
			name:     "a code is trimmed and put in upper case",
			change:   func(terms *domain.Terms) { terms.Code = " welcome10 " },
			wantCode: "WELCOME10",
		},
		{
			name:    "a blank code",
			change:  func(terms *domain.Terms) { terms.Code = " " },
			wantErr: domain.ErrInvalidCode,
		},
		{
			name:    "an unknown kind",
			change:  func(terms *domain.Terms) { terms.Kind = "gift" },
			wantErr: domain.ErrInvalidKind,
		},
		{
			name:    "more than all of the subtotal",
			change:  func(terms *domain.Terms) { terms.Value = 101 },
			wantErr: domain.ErrInvalidValue,
		},
		{
			name:    "a fixed amount of nothing",
			change:  func(terms *domain.Terms) { terms.Kind, terms.Value = domain.KindFixed, 0 },
			wantErr: domain.ErrInvalidValue,
		},
		{
			name:    "a minimum below 0",
			change:  func(terms *domain.Terms) { terms.MinSubtotal = -1 },
			wantErr: domain.ErrInvalidMinSubtotal,
		},
		{
			name: "a maximum on a fixed amount",
			change: func(terms *domain.Terms) {
				terms.Kind, terms.Value, terms.MaxDiscount = domain.KindFixed, 500, 400
			},
			wantErr: domain.ErrInvalidMaxDiscount,
		},
		{
			name:    "a window that ends as it starts",
			change:  func(terms *domain.Terms) { terms.ValidUntil = terms.ValidFrom },
			wantErr: domain.ErrInvalidWindow,
		},
		{
			name:    "a quota of none",
			change:  func(terms *domain.Terms) { terms.Quota = 0 },
			wantErr: domain.ErrInvalidQuota,
		},
		{
			name:    "more uses for an account than there are",
			change:  func(terms *domain.Terms) { terms.PerAccount = 101 },
			wantErr: domain.ErrInvalidPerAccount,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			voucher, err := domain.NewVoucher("voucher-1", termsWith(tc.change), baseTime)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewVoucher = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && voucher.Terms().Code != tc.wantCode {
				t.Errorf("Code = %q, want %q", voucher.Terms().Code, tc.wantCode)
			}
		})
	}
}

// Quote gives the discount of the terms, never above the subtotal, and says why a voucher cannot be used.
func TestVoucherQuote(t *testing.T) {
	percent := func(value, maxDiscount int64) func(terms *domain.Terms) {
		return func(terms *domain.Terms) { terms.Value, terms.MaxDiscount = value, maxDiscount }
	}
	fixed := func(terms *domain.Terms) { terms.Kind, terms.Value = domain.KindFixed, 3000 }
	tCases := []struct {
		name        string
		change      func(terms *domain.Terms)
		use         domain.Use
		accountUses int
		subtotal    int64
		at          time.Time
		want        int64
		wantErr     error
	}{
		{name: "a percentage", change: percent(10, 0), subtotal: 10000, at: baseTime, want: 1000},
		{name: "a percentage up to its maximum", change: percent(50, 2000), subtotal: 10000, at: baseTime, want: 2000},
		{name: "a percentage rounded down", change: percent(10, 0), subtotal: 99, at: baseTime, want: 9},
		{name: "a fixed amount", change: fixed, subtotal: 10000, at: baseTime, want: 3000},
		{name: "never more than the subtotal", change: fixed, subtotal: 2000, at: baseTime, want: 2000},
		{
			name:     "under the minimum",
			change:   func(terms *domain.Terms) { terms.MinSubtotal = 5000 },
			subtotal: 4999,
			at:       baseTime,
			wantErr:  domain.ErrNotApplicable,
		},
		{
			name:     "before the window",
			change:   percent(10, 0),
			subtotal: 10000,
			at:       baseTime.Add(-time.Second),
			wantErr:  domain.ErrNotApplicable,
		},
		{
			name:     "at the end of the window",
			change:   percent(10, 0),
			subtotal: 10000,
			at:       baseTime.Add(24 * time.Hour),
			wantErr:  domain.ErrNotApplicable,
		},
		{
			name:        "an account that used it",
			change:      percent(10, 0),
			accountUses: 1,
			subtotal:    10000,
			at:          baseTime,
			wantErr:     domain.ErrAccountLimit,
		},
		{
			name:     "no use left, counting those only held",
			change:   func(terms *domain.Terms) { terms.Quota = 3 },
			use:      domain.Use{Held: 1, Redeemed: 2},
			subtotal: 10000,
			at:       baseTime,
			wantErr:  domain.ErrExhausted,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			voucher := domain.RestoreVoucher(domain.VoucherStored{Terms: termsWith(tc.change), Use: tc.use})

			got, err := voucher.Quote(tc.accountUses, tc.subtotal, tc.at)

			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Errorf("Quote = %d, %v, want %d, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
