package review_test

import (
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review"
)

// LoadConfig reads the REVIEW_* settings, with defaults, and names each one it refuses.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         review.Config
		wantProblems []string // the keys the error must name; none means no error
	}{
		{name: "no settings give the defaults", want: review.Config{DefaultPageSize: 20, MaxPageSize: 100}},
		{
			name: "set values are used",
			env:  map[string]string{"REVIEW_DEFAULT_PAGE_SIZE": "10", "REVIEW_MAX_PAGE_SIZE": "50"},
			want: review.Config{DefaultPageSize: 10, MaxPageSize: 50},
		},
		{
			name:         "a default above the maximum is named",
			env:          map[string]string{"REVIEW_DEFAULT_PAGE_SIZE": "200"},
			wantProblems: []string{"REVIEW_DEFAULT_PAGE_SIZE"},
		},
		{
			name:         "a page size of nothing is named",
			env:          map[string]string{"REVIEW_MAX_PAGE_SIZE": "0"},
			wantProblems: []string{"REVIEW_MAX_PAGE_SIZE"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := review.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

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
