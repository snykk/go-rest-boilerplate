//go:build integration

package ratelimit_test

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
)

// times returns n copies of value.
func times[T any](n int, value T) []T {
	return slices.Repeat([]T{value}, n)
}

// Middleware passes on the requests within a key's limit and answers the others 429 rate_limited with a
// Retry-After of whole seconds, counting them in rate_limited_total; each key has a limit of its own. While
// Redis fails it passes every request on, logs a WARN for each and counts it in ratelimit_errors_total instead.
func TestRateLimit(t *testing.T) {
	const (
		alice = "192.0.2.1"
		bob   = "192.0.2.2"
	)
	tCases := []struct {
		name         string
		clients      []string
		closed       bool
		wantStatuses []int
		wantLimited  int64
		wantErrors   int64
	}{
		{
			name:         "the eleventh request of a 10/min limit is refused",
			clients:      times(11, alice),
			wantStatuses: append(times(10, http.StatusNoContent), http.StatusTooManyRequests),
			wantLimited:  1,
		},
		{
			name:    "two keys are counted apart",
			clients: append(times(10, alice), bob, alice),
			wantStatuses: append(times(10, http.StatusNoContent),
				http.StatusNoContent, http.StatusTooManyRequests),
			wantLimited: 1,
		},
		{
			name:         "requests pass while Redis is down",
			clients:      times(11, alice),
			closed:       true,
			wantStatuses: times(11, http.StatusNoContent),
			wantErrors:   11,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, ratelimit.Limit{Rate: 10, Period: time.Minute})
			if tc.closed {
				_ = f.client.Close()
			}

			for n, client := range tc.clients {
				got := f.send(client)

				if got.Code != tc.wantStatuses[n] {
					t.Fatalf("request %d from %s: status = %d, want %d", n+1, client, got.Code, tc.wantStatuses[n])
				}
				if got.Code != http.StatusTooManyRequests {
					continue
				}
				if code := problemCode(t, got); code != "rate_limited" {
					t.Errorf("request %d: code = %q, want rate_limited", n+1, code)
				}
				retryAfter, err := strconv.Atoi(got.Header().Get("Retry-After"))
				if err != nil || retryAfter < 1 || retryAfter > 60 {
					t.Errorf("request %d: Retry-After = %q, want whole seconds from 1 to 60", n+1,
						got.Header().Get("Retry-After"))
				}
			}

			wantServed := 0
			for _, status := range tc.wantStatuses {
				if status == http.StatusNoContent {
					wantServed++
				}
			}
			if f.served != wantServed {
				t.Errorf("handler ran %d times, want %d", f.served, wantServed)
			}
			if got := f.counted(t, "rate_limited_total"); got != tc.wantLimited {
				t.Errorf("rate_limited_total = %d, want %d", got, tc.wantLimited)
			}
			if got := f.counted(t, "ratelimit_errors_total"); got != tc.wantErrors {
				t.Errorf("ratelimit_errors_total = %d, want %d", got, tc.wantErrors)
			}
			warnings := f.warnings(t)
			if int64(len(warnings)) != tc.wantErrors {
				t.Fatalf("WARN records = %d, want %d: %v", len(warnings), tc.wantErrors, warnings)
			}
			for _, warning := range warnings {
				if warning["msg"] != "rate limit check failed" || warning["group"] != group || warning["error"] == nil {
					t.Errorf("WARN record = %v, want rate limit check failed with group %s and the error",
						warning, group)
				}
			}
		})
	}
}
