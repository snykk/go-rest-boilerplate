package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

// TotalsOf adds each currency up on its own, and Net goes below 0 when more went back than came in.
func TestTotalsOf(t *testing.T) {
	monday := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	tuesday := monday.AddDate(0, 0, 1)
	days := []domain.DailySales{
		{Day: monday, Currency: "USD", Orders: 2, Revenue: 5000},
		{Day: tuesday, Currency: "EUR", Orders: 1, Revenue: 900},
		{Day: tuesday, Currency: "USD", Refunds: 7000},
	}

	got := domain.TotalsOf(days)

	want := []domain.Total{
		{Currency: "EUR", Orders: 1, Revenue: 900},
		{Currency: "USD", Orders: 2, Revenue: 5000, Refunds: 7000},
	}
	if !slices.Equal(got, want) {
		t.Errorf("TotalsOf = %+v, want %+v", got, want)
	}
	if day, total := days[2].Net(), got[1].Net(); day != -7000 || total != -2000 {
		t.Errorf("Net = %d of the day and %d of the period, want -7000 and -2000", day, total)
	}
	if none := domain.TotalsOf(nil); len(none) != 0 {
		t.Errorf("TotalsOf(nil) = %+v, want none", none)
	}
}

// DayOf goes by UTC, whatever zone the time is in.
func TestDayOf(t *testing.T) {
	jakarta := time.FixedZone("WIB", 7*60*60)
	first, second := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	tCases := []struct {
		name string
		at   time.Time
		want time.Time
	}{
		{name: "midnight", at: first, want: first},
		{name: "just before the next one", at: second.Add(-time.Nanosecond), want: first},
		{name: "the next one", at: second, want: second},
		{name: "the next day elsewhere", at: time.Date(2026, 12, 29, 6, 59, 59, 0, jakarta), want: first},
		{name: "midnight, told elsewhere", at: time.Date(2026, 12, 29, 7, 0, 0, 0, jakarta), want: second},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := domain.DayOf(tc.at); got != tc.want {
				t.Errorf("DayOf(%v) = %v, want %v", tc.at, got, tc.want)
			}
		})
	}
}
