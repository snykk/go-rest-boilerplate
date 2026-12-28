package ratelimit_test

import (
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
)

// ParseLimit reads a rate written as N/s, N/min or N/h, N a positive integer, and refuses any other text.
func TestParseLimit(t *testing.T) {
	tCases := []struct {
		name    string
		value   string
		want    ratelimit.Limit
		wantErr bool
	}{
		{
			name:  "a rate per minute is read",
			value: "120/min",
			want:  ratelimit.Limit{Rate: 120, Period: time.Minute},
		},
		{
			name:  "a rate per second is read",
			value: "10/s",
			want:  ratelimit.Limit{Rate: 10, Period: time.Second},
		},
		{
			name:  "a rate per hour is read",
			value: "5/h",
			want:  ratelimit.Limit{Rate: 5, Period: time.Hour},
		},
		{name: "an empty value is refused", value: "", wantErr: true},
		{name: "a rate of zero is refused", value: "0/min", wantErr: true},
		{name: "a negative rate is refused", value: "-1/min", wantErr: true},
		{name: "a rate that is not a number is refused", value: "x/min", wantErr: true},
		{name: "a period other than s, min or h is refused", value: "10/day", wantErr: true},
		{name: "a rate without a period is refused", value: "10", wantErr: true},
		{name: "a rate with spaces is refused", value: "10 / min", wantErr: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ratelimit.ParseLimit(tc.value)

			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseLimit(%q) = %+v, nil; want an error", tc.value, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseLimit(%q) = %v, want no error", tc.value, err)
			}
			if got != tc.want {
				t.Errorf("ParseLimit(%q) = %+v, want %+v", tc.value, got, tc.want)
			}
		})
	}
}
