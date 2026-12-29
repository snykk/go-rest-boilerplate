package ratelimit

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Limit is how many requests a key may make in a period.
type Limit struct {
	// Rate is the most requests a key may make in a Period. A key that made none for a Period may make Rate at
	// once; after that, one more every Period/Rate.
	Rate int
	// Period is the time Rate requests are spread over.
	Period time.Duration
}

// ParseLimit reads a limit written as N/s, N/min or N/h, N a positive integer, such as 120/min. It returns an
// error for any other text, spaces included.
func ParseLimit(s string) (Limit, error) {
	count, unit, _ := strings.Cut(s, "/")
	rate, err := strconv.Atoi(count)
	period, ok := periodOf(unit)
	if err != nil || rate < 1 || !ok {
		return Limit{}, fmt.Errorf("rate limit %q: want N/s, N/min or N/h with N a positive integer", s)
	}
	return Limit{
		Rate:   rate,
		Period: period,
	}, nil
}

// periodOf returns the period unit names in a limit, and false when unit names none.
func periodOf(unit string) (time.Duration, bool) {
	switch unit {
	case "s":
		return time.Second, true
	case "min":
		return time.Minute, true
	case "h":
		return time.Hour, true
	}
	return 0, false
}
