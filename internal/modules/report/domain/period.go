package domain

import "time"

// The lengths of a period, in days.
const (
	defaultDays = 30
	maxDays     = 366
)

// Period is the days from From to To, both included, each as its midnight in UTC.
type Period struct {
	From time.Time
	To   time.Time
}

// NewPeriod returns the period from the day of from to that of to. Without to, which is then zero, it ends on the day
// of now; without from it has 30 days. It returns ErrInvalidPeriod for one that ends before it starts or has more than
// 366 days.
func NewPeriod(from, to, now time.Time) (Period, error) {
	if to.IsZero() {
		to = now
	}
	to = DayOf(to)
	if from.IsZero() {
		from = to.AddDate(0, 0, 1-defaultDays)
	}
	from = DayOf(from)
	if to.Before(from) || from.AddDate(0, 0, maxDays-1).Before(to) {
		return Period{}, ErrInvalidPeriod
	}
	return Period{From: from, To: to}, nil
}
