package stream_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// defaultsWith returns the configuration that no setting gives, changed by change.
func defaultsWith(change func(c *stream.Config)) stream.Config {
	settings := stream.Config{
		MaxLen:         100000,
		ClaimIdle:      30 * time.Second,
		MaxDeliveries:  5,
		Concurrency:    4,
		HandlerTimeout: 10 * time.Second,
	}
	if change != nil {
		change(&settings)
	}
	return settings
}

// LoadConfig reads the STREAM_* settings with their defaults, and reports every invalid setting in one error,
// including a handler timeout that is not shorter than the claim idle time.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         stream.Config
		wantProblems []string
	}{
		{
			name: "no setting gives the defaults",
			want: defaultsWith(nil),
		},
		{
			name: "every setting is read",
			env: map[string]string{
				"STREAM_MAX_LEN":         "5000",
				"STREAM_CLAIM_IDLE":      "1m",
				"STREAM_MAX_DELIVERIES":  "8",
				"STREAM_CONCURRENCY":     "16",
				"STREAM_HANDLER_TIMEOUT": "45s",
			},
			want: defaultsWith(func(c *stream.Config) {
				c.MaxLen = 5000
				c.ClaimIdle = time.Minute
				c.MaxDeliveries = 8
				c.Concurrency = 16
				c.HandlerTimeout = 45 * time.Second
			}),
		},
		{
			name: "invalid settings are reported together",
			env: map[string]string{
				"STREAM_MAX_LEN":         "0",
				"STREAM_CLAIM_IDLE":      "soon",
				"STREAM_MAX_DELIVERIES":  "-1",
				"STREAM_CONCURRENCY":     "many",
				"STREAM_HANDLER_TIMEOUT": "-5s",
			},
			wantProblems: []string{
				"STREAM_MAX_LEN",
				"STREAM_CLAIM_IDLE",
				"STREAM_MAX_DELIVERIES",
				"STREAM_CONCURRENCY",
				"STREAM_HANDLER_TIMEOUT",
			},
		},
		{
			name:         "a handler timeout as long as the claim idle time is refused",
			env:          map[string]string{"STREAM_CLAIM_IDLE": "10s"},
			wantProblems: []string{"STREAM_HANDLER_TIMEOUT"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := stream.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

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
