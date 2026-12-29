package fakepay_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// LoadConfig reads the FAKEPAY_* settings, with defaults for a stack on one machine, and names each one it refuses.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         fakepay.Config
		wantProblems []string // the keys the error must name; none means no error
	}{
		{
			name: "the secrets alone give the defaults",
			env:  map[string]string{"FAKEPAY_API_KEY": "key", "FAKEPAY_WEBHOOK_SECRET": "secret"},
			want: fakepay.Config{
				Addr:          ":8090",
				PublicURL:     "http://localhost:8090",
				APIKey:        config.NewSecret("key"),
				WebhookURL:    "http://localhost:8080/v1/payments/webhook",
				WebhookSecret: config.NewSecret("secret"),
				WebhookDelay:  time.Minute,
			},
		},
		{
			name: "set values are used",
			env: map[string]string{
				"FAKEPAY_ADDR":               ":9000",
				"FAKEPAY_PUBLIC_URL":         "https://pay.example.com",
				"FAKEPAY_API_KEY":            "key",
				"FAKEPAY_WEBHOOK_URL":        "http://api:8080/hook",
				"FAKEPAY_WEBHOOK_SECRET":     "secret",
				"FAKEPAY_WEBHOOK_DELAY":      "5s",
				"FAKEPAY_DUPLICATE_WEBHOOKS": "true",
			},
			want: fakepay.Config{
				Addr:              ":9000",
				PublicURL:         "https://pay.example.com",
				APIKey:            config.NewSecret("key"),
				WebhookURL:        "http://api:8080/hook",
				WebhookSecret:     config.NewSecret("secret"),
				WebhookDelay:      5 * time.Second,
				DuplicateWebhooks: true,
			},
		},
		{
			name:         "missing secrets and invalid URLs are named together",
			env:          map[string]string{"FAKEPAY_PUBLIC_URL": "pay", "FAKEPAY_WEBHOOK_URL": "hook"},
			wantProblems: []string{"FAKEPAY_API_KEY", "FAKEPAY_WEBHOOK_SECRET", "FAKEPAY_PUBLIC_URL", "FAKEPAY_WEBHOOK_URL"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fakepay.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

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
