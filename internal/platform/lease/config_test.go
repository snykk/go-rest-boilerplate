package lease_test

import (
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
)

// LoadConfig reads LEASE_TTL, 30s by default, and reports a TTL that is not a duration of at least a
// second.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name        string
		env         map[string]string
		want        lease.Config
		wantProblem bool
	}{
		{
			name: "no setting gives the default",
			want: lease.Config{TTL: 30 * time.Second},
		},
		{
			name: "the setting is read",
			env:  map[string]string{"LEASE_TTL": "45s"},
			want: lease.Config{TTL: 45 * time.Second},
		},
		{
			name:        "a TTL that is not a duration is reported",
			env:         map[string]string{"LEASE_TTL": "soon"},
			wantProblem: true,
		},
		{
			name:        "a TTL of zero is reported",
			env:         map[string]string{"LEASE_TTL": "0s"},
			wantProblem: true,
		},
		{
			name: "a TTL of a second is the shortest",
			env:  map[string]string{"LEASE_TTL": "1s"},
			want: lease.Config{TTL: time.Second},
		},
		{
			name:        "a TTL under a second is reported",
			env:         map[string]string{"LEASE_TTL": "999ms"},
			wantProblem: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := lease.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

			if tc.wantProblem {
				if err == nil || !strings.Contains(err.Error(), "LEASE_TTL") {
					t.Fatalf("LoadConfig error = %v, want one naming LEASE_TTL", err)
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
