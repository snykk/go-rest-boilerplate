// Package domain holds what the store sold and gave back, day by day, and the periods it is reported for.
package domain

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// DailySales is what the store sold and gave back on one day in one currency. Amounts are in its minor unit.
type DailySales struct {
	// Day is the day's midnight, in UTC.
	Day      time.Time
	Currency string
	// Orders is how many orders were paid.
	Orders int
	// Revenue is what those orders cost.
	Revenue int64
	// Refunds is what went back to customers that day, for orders paid on any day.
	Refunds int64
}

// Net returns what the day brought in less what went back, which is negative when more went back.
func (s DailySales) Net() int64 { return s.Revenue - s.Refunds }

// Total is what the store sold and gave back in one currency over a period, in its minor unit.
type Total struct {
	Currency string
	Orders   int
	Revenue  int64
	Refunds  int64
}

// Net returns what the period brought in less what went back, which is negative when more went back.
func (t Total) Net() int64 { return t.Revenue - t.Refunds }

// TotalsOf adds the days up, each currency on its own, and returns the totals by currency.
func TotalsOf(days []DailySales) []Total {
	totals := map[string]Total{}
	for _, day := range days {
		total := totals[day.Currency]
		totals[day.Currency] = Total{
			Currency: day.Currency,
			Orders:   total.Orders + day.Orders,
			Revenue:  total.Revenue + day.Revenue,
			Refunds:  total.Refunds + day.Refunds,
		}
	}
	return slices.SortedFunc(maps.Values(totals), func(a, b Total) int { return cmp.Compare(a.Currency, b.Currency) })
}

// DayOf returns the day at falls on in UTC, as its midnight.
func DayOf(at time.Time) time.Time {
	year, month, day := at.UTC().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
