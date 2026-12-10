package outbox_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
)

// LoadConfig reads the OUTBOX_* settings with their defaults and reports every invalid setting in one error.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         outbox.Config
		wantProblems []string
	}{
		{
			name: "no settings give the defaults",
			want: outbox.Config{
				PollInterval: time.Second,
				BatchSize:    100,
				Retention:    168 * time.Hour,
			},
		},
		{
			name: "every setting is read",
			env: map[string]string{
				"OUTBOX_POLL_INTERVAL": "250ms",
				"OUTBOX_BATCH_SIZE":    "20",
				"OUTBOX_RETENTION":     "24h",
			},
			want: outbox.Config{
				PollInterval: 250 * time.Millisecond,
				BatchSize:    20,
				Retention:    24 * time.Hour,
			},
		},
		{
			name: "every invalid setting is reported together",
			env: map[string]string{
				"OUTBOX_POLL_INTERVAL": "soon",
				"OUTBOX_BATCH_SIZE":    "0",
				"OUTBOX_RETENTION":     "-1h",
			},
			wantProblems: []string{"OUTBOX_POLL_INTERVAL", "OUTBOX_BATCH_SIZE", "OUTBOX_RETENTION"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := outbox.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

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
