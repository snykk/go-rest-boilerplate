package payment_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/payment"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpclient"
)

// LoadConfig reads the PAYMENT_* settings, with defaults for a provider on the same machine, and names each one it
// refuses.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         payment.Config
		wantProblems []string // the keys the error must name; none means no error
	}{
		{
			name: "the secrets alone give the defaults",
			env:  map[string]string{"PAYMENT_PROVIDER_API_KEY": "key", "PAYMENT_WEBHOOK_SECRET": "secret"},
			want: payment.Config{
				ProviderURL:      "http://localhost:8090",
				ProviderAPIKey:   config.NewSecret("key"),
				Call:             httpclient.Config{Timeout: 5 * time.Second, Retries: 2, Backoff: 200 * time.Millisecond},
				WebhookSecret:    config.NewSecret("secret"),
				WebhookTolerance: 5 * time.Minute,
				ReconcileAfter:   2 * time.Minute,
			},
		},
		{
			name: "set values are used",
			env: map[string]string{
				"PAYMENT_PROVIDER_URL":      "https://pay.example.com",
				"PAYMENT_PROVIDER_API_KEY":  "key",
				"PAYMENT_CALL_TIMEOUT":      "3s",
				"PAYMENT_CALL_RETRIES":      "0",
				"PAYMENT_CALL_BACKOFF":      "1s",
				"PAYMENT_WEBHOOK_SECRET":    "secret",
				"PAYMENT_WEBHOOK_TOLERANCE": "1m",
				"PAYMENT_RECONCILE_AFTER":   "30s",
			},
			want: payment.Config{
				ProviderURL:      "https://pay.example.com",
				ProviderAPIKey:   config.NewSecret("key"),
				Call:             httpclient.Config{Timeout: 3 * time.Second, Backoff: time.Second},
				WebhookSecret:    config.NewSecret("secret"),
				WebhookTolerance: time.Minute,
				ReconcileAfter:   30 * time.Second,
			},
		},
		{
			name: "missing secrets and invalid values are named together",
			env: map[string]string{
				"PAYMENT_PROVIDER_URL":      "pay",
				"PAYMENT_CALL_TIMEOUT":      "0s",
				"PAYMENT_WEBHOOK_TOLERANCE": "soon",
				"PAYMENT_RECONCILE_AFTER":   "0s",
			},
			wantProblems: []string{
				"PAYMENT_PROVIDER_URL",
				"PAYMENT_PROVIDER_API_KEY",
				"PAYMENT_CALL_TIMEOUT",
				"PAYMENT_WEBHOOK_SECRET",
				"PAYMENT_WEBHOOK_TOLERANCE",
				"PAYMENT_RECONCILE_AFTER",
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := payment.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

			if (err != nil) != (len(tc.wantProblems) > 0) {
				t.Fatalf("LoadConfig = %v, want an error naming %v", err, tc.wantProblems)
			}
			for _, key := range tc.wantProblems {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("LoadConfig = %v, want it to name %s", err, key)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("LoadConfig = %+v, want %+v", got, tc.want)
			}
		})
	}
}
