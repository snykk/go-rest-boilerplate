package httpclient_test

import (
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpclient"
)

// LoadConfig reads <prefix>TIMEOUT, 5s by default, <prefix>RETRIES, 2 by default and 0 or more, and
// <prefix>BACKOFF, 200ms by default, and reports every invalid setting in one error under its prefixed name.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		prefix       string
		env          map[string]string
		want         httpclient.Config
		wantProblems []string
	}{
		{
			name:   "no setting gives the defaults",
			prefix: "PAYMENT_",
			want: httpclient.Config{
				Timeout: 5 * time.Second,
				Retries: 2,
				Backoff: 200 * time.Millisecond,
			},
		},
		{
			name:   "every setting is read under the prefix",
			prefix: "PAYMENT_",
			env: map[string]string{
				"PAYMENT_TIMEOUT": "2s",
				"PAYMENT_RETRIES": "4",
				"PAYMENT_BACKOFF": "50ms",
			},
			want: httpclient.Config{
				Timeout: 2 * time.Second,
				Retries: 4,
				Backoff: 50 * time.Millisecond,
			},
		},
		{
			name:   "settings under another prefix are not read",
			prefix: "SHIPPING_",
			env: map[string]string{
				"PAYMENT_TIMEOUT": "2s",
				"PAYMENT_RETRIES": "4",
			},
			want: httpclient.Config{
				Timeout: 5 * time.Second,
				Retries: 2,
				Backoff: 200 * time.Millisecond,
			},
		},
		{
			name:   "zero retries are accepted",
			prefix: "PAYMENT_",
			env:    map[string]string{"PAYMENT_RETRIES": "0"},
			want: httpclient.Config{
				Timeout: 5 * time.Second,
				Retries: 0,
				Backoff: 200 * time.Millisecond,
			},
		},
		{
			name:   "invalid settings are reported together",
			prefix: "PAYMENT_",
			env: map[string]string{
				"PAYMENT_TIMEOUT": "soon",
				"PAYMENT_RETRIES": "-1",
				"PAYMENT_BACKOFF": "0s",
			},
			wantProblems: []string{"PAYMENT_TIMEOUT", "PAYMENT_RETRIES", "PAYMENT_BACKOFF"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := httpclient.LoadConfig(func(key string) (string, bool) {
				value, ok := tc.env[key]
				return value, ok
			}, tc.prefix)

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
			if got != tc.want {
				t.Errorf("LoadConfig = %+v, want %+v", got, tc.want)
			}
		})
	}
}
