package ratelimit_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
)

// defaultsWith returns the configuration that no setting gives, changed by change.
func defaultsWith(change func(c *ratelimit.Config)) ratelimit.Config {
	settings := ratelimit.Config{
		Public:   ratelimit.Limit{Rate: 120, Period: time.Minute},
		Login:    ratelimit.Limit{Rate: 10, Period: time.Minute},
		Checkout: ratelimit.Limit{Rate: 10, Period: time.Minute},
		Payment:  ratelimit.Limit{Rate: 10, Period: time.Minute},
	}
	if change != nil {
		change(&settings)
	}
	return settings
}

// LoadConfig reads the RATE_LIMIT_* settings with their defaults, and reports every one that is not a rate
// ParseLimit reads in one error.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         ratelimit.Config
		wantProblems []string
	}{
		{
			name: "no setting gives the defaults",
			want: defaultsWith(nil),
		},
		{
			name: "every setting is read",
			env: map[string]string{
				"RATE_LIMIT_PUBLIC":   "300/min",
				"RATE_LIMIT_LOGIN":    "5/min",
				"RATE_LIMIT_CHECKOUT": "2/s",
				"RATE_LIMIT_PAYMENT":  "100/h",
			},
			want: defaultsWith(func(c *ratelimit.Config) {
				c.Public = ratelimit.Limit{Rate: 300, Period: time.Minute}
				c.Login = ratelimit.Limit{Rate: 5, Period: time.Minute}
				c.Checkout = ratelimit.Limit{Rate: 2, Period: time.Second}
				c.Payment = ratelimit.Limit{Rate: 100, Period: time.Hour}
			}),
		},
		{
			name: "invalid settings are reported together",
			env: map[string]string{
				"RATE_LIMIT_PUBLIC":   "0/min",
				"RATE_LIMIT_LOGIN":    "x/min",
				"RATE_LIMIT_CHECKOUT": "10/day",
				"RATE_LIMIT_PAYMENT":  "10",
			},
			wantProblems: []string{
				"RATE_LIMIT_PUBLIC",
				"RATE_LIMIT_LOGIN",
				"RATE_LIMIT_CHECKOUT",
				"RATE_LIMIT_PAYMENT",
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ratelimit.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

			if len(tc.wantProblems) > 0 {
				if err == nil {
					t.Fatalf("LoadConfig = nil error, want one naming %v", tc.wantProblems)
				}
				for _, key := range tc.wantProblems {
					if !strings.Contains(err.Error(), key) {
						t.Errorf("LoadConfig error = %q, want it to name %s", err, key)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadConfig = %v, want no error", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("LoadConfig = %+v, want %+v", got, tc.want)
			}
		})
	}
}
