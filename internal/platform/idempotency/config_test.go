package idempotency_test

import (
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/idempotency"
)

// LoadConfig reads IDEMPOTENCY_TTL, 24h by default, and IDEMPOTENCY_LOCK_TTL, 30s by default, and reports every
// invalid setting in one error, including a lock TTL under a second or not shorter than the TTL.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         idempotency.Config
		wantProblems []string
	}{
		{
			name: "no setting gives the defaults",
			want: idempotency.Config{TTL: 24 * time.Hour, LockTTL: 30 * time.Second},
		},
		{
			name: "every setting is read",
			env: map[string]string{
				"IDEMPOTENCY_TTL":      "48h",
				"IDEMPOTENCY_LOCK_TTL": "1m",
			},
			want: idempotency.Config{TTL: 48 * time.Hour, LockTTL: time.Minute},
		},
		{
			name: "invalid settings are reported together",
			env: map[string]string{
				"IDEMPOTENCY_TTL":      "soon",
				"IDEMPOTENCY_LOCK_TTL": "-1s",
			},
			wantProblems: []string{"IDEMPOTENCY_TTL", "IDEMPOTENCY_LOCK_TTL"},
		},
		{
			name:         "a lock TTL as long as the TTL is refused",
			env:          map[string]string{"IDEMPOTENCY_TTL": "30s"},
			wantProblems: []string{"IDEMPOTENCY_LOCK_TTL"},
		},
		{
			name:         "a lock TTL under a second is refused",
			env:          map[string]string{"IDEMPOTENCY_LOCK_TTL": "500us"},
			wantProblems: []string{"IDEMPOTENCY_LOCK_TTL"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := idempotency.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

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
