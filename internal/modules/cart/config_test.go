package cart_test

import (
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/cart"
)

// LoadConfig reads CART_TTL, 30 days unless it is set, and refuses by its name a value that is no positive duration.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name    string
		env     map[string]string
		want    time.Duration
		wantErr bool
	}{
		{name: "nothing set gives the default", want: 720 * time.Hour},
		{name: "a set value is used", env: map[string]string{"CART_TTL": "48h"}, want: 48 * time.Hour},
		{name: "a value that is no duration", env: map[string]string{"CART_TTL": "a month"}, wantErr: true},
		{name: "a TTL of nothing", env: map[string]string{"CART_TTL": "0s"}, wantErr: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := cart.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

			if tc.wantErr != (err != nil && strings.Contains(err.Error(), "CART_TTL")) || got.TTL != tc.want {
				t.Errorf("LoadConfig = %+v, %v, want %v, an error naming CART_TTL: %t", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
