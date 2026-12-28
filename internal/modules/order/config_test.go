package order_test

import (
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order"
)

// LoadConfig reads the ORDER_* settings, with defaults, and names each one it refuses.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         order.Config
		wantProblems []string // the keys the error must name; none means no error
	}{
		{
			name: "no settings give the defaults",
			want: order.Config{PaymentWindow: 15 * time.Minute, DefaultPageSize: 20, MaxPageSize: 100},
		},
		{
			name: "set values are used",
			env: map[string]string{
				"ORDER_PAYMENT_WINDOW":    "1m",
				"ORDER_DEFAULT_PAGE_SIZE": "10",
				"ORDER_MAX_PAGE_SIZE":     "50",
			},
			want: order.Config{PaymentWindow: time.Minute, DefaultPageSize: 10, MaxPageSize: 50},
		},
		{
			name:         "a payment window under a minute and a default above the maximum are named together",
			env:          map[string]string{"ORDER_PAYMENT_WINDOW": "59s", "ORDER_DEFAULT_PAGE_SIZE": "200"},
			wantProblems: []string{"ORDER_PAYMENT_WINDOW", "ORDER_DEFAULT_PAGE_SIZE"},
		},
		{
			name:         "a window and a page size of nothing are named together",
			env:          map[string]string{"ORDER_PAYMENT_WINDOW": "0s", "ORDER_MAX_PAGE_SIZE": "0"},
			wantProblems: []string{"ORDER_PAYMENT_WINDOW", "ORDER_MAX_PAGE_SIZE"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := order.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

			if (err != nil) != (len(tc.wantProblems) > 0) {
				t.Fatalf("LoadConfig = %v, want an error naming %v", err, tc.wantProblems)
			}
			for _, key := range tc.wantProblems {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("LoadConfig = %v, want it to name %s", err, key)
				}
			}
			if got != tc.want {
				t.Errorf("LoadConfig = %+v, want %+v", got, tc.want)
			}
		})
	}
}
