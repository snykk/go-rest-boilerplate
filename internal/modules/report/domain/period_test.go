package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

// NewPeriod ends today and has 30 days unless it is asked for others, 366 at most and 1 at least.
func TestNewPeriod(t *testing.T) {
	day := func(text string) time.Time {
		t.Helper()
		if text == "" {
			return time.Time{}
		}
		parsed, err := time.Parse(time.DateOnly, text)
		if err != nil {
			t.Fatalf("Parse = %v, want nil", err)
		}
		return parsed
	}
	now := time.Date(2026, 12, 30, 23, 59, 0, 0, time.UTC)
	tCases := []struct {
		name     string
		from     string
		to       string
		wantFrom string
		wantTo   string
		want     error
	}{
		{name: "nothing asked for", wantFrom: "2026-12-01", wantTo: "2026-12-30"},
		{name: "only a start", from: "2026-12-29", wantFrom: "2026-12-29", wantTo: "2026-12-30"},
		{name: "only an end", to: "2026-03-01", wantFrom: "2026-01-31", wantTo: "2026-03-01"},
		{name: "one day", from: "2026-12-28", to: "2026-12-28", wantFrom: "2026-12-28", wantTo: "2026-12-28"},
		{name: "366 days", from: "2025-12-30", to: "2026-12-30", wantFrom: "2025-12-30", wantTo: "2026-12-30"},
		{name: "367 days", from: "2025-12-29", to: "2026-12-30", want: domain.ErrInvalidPeriod},
		{name: "an end before the start", from: "2026-12-28", to: "2026-12-27", want: domain.ErrInvalidPeriod},
		{name: "a start after today", from: "2026-12-31", want: domain.ErrInvalidPeriod},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.NewPeriod(day(tc.from), day(tc.to), now)

			want := domain.Period{From: day(tc.wantFrom), To: day(tc.wantTo)}
			if got != want || !errors.Is(err, tc.want) {
				t.Errorf("NewPeriod = %+v, %v, want %+v, %v", got, err, want, tc.want)
			}
		})
	}
}
