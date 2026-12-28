package catalog_test

import (
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog"
)

// LoadConfig reads the CATALOG_* settings, with defaults, and names each one it refuses.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         catalog.Config
		wantProblems []string // the keys the error must name; none means no error
	}{
		{
			name: "no settings give the defaults",
			want: catalog.Config{
				Currency:        "USD",
				CacheTTL:        time.Minute,
				DefaultPageSize: 20,
				MaxPageSize:     100,
			},
		},
		{
			name: "set values are used",
			env: map[string]string{
				"CATALOG_CURRENCY":          "IDR",
				"CATALOG_CACHE_TTL":         "5s",
				"CATALOG_DEFAULT_PAGE_SIZE": "10",
				"CATALOG_MAX_PAGE_SIZE":     "50",
			},
			want: catalog.Config{
				Currency:        "IDR",
				CacheTTL:        5 * time.Second,
				DefaultPageSize: 10,
				MaxPageSize:     50,
			},
		},
		{
			name: "every refused setting is named",
			env: map[string]string{
				"CATALOG_CURRENCY":          "usd",
				"CATALOG_CACHE_TTL":         "10us",
				"CATALOG_DEFAULT_PAGE_SIZE": "200",
			},
			wantProblems: []string{"CATALOG_CURRENCY", "CATALOG_CACHE_TTL", "CATALOG_DEFAULT_PAGE_SIZE"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := catalog.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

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
