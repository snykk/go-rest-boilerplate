package redis_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/redis"
)

const (
	password = "s3cret"
	redisURL = "redis://:" + password + "@cache.example.com:6380/2"
)

// defaultsWith returns the configuration that REDIS_URL alone gives, changed by change.
func defaultsWith(change func(c *redis.Config)) redis.Config {
	settings := redis.Config{
		URL:         config.NewSecret(redisURL),
		PoolSize:    10,
		DialTimeout: 5 * time.Second,
		ReadTimeout: 3 * time.Second,
	}
	if change != nil {
		change(&settings)
	}
	return settings
}

// LoadConfig requires REDIS_URL, reads the other REDIS_* settings with their defaults, reports every invalid or
// missing setting in one error, and never prints the URL, in the configuration or in the error.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         redis.Config
		wantProblems []string
	}{
		{
			name: "the URL alone gives the defaults",
			env:  map[string]string{"REDIS_URL": redisURL},
			want: defaultsWith(nil),
		},
		{
			name: "every setting is read",
			env: map[string]string{
				"REDIS_URL":          redisURL,
				"REDIS_POOL_SIZE":    "25",
				"REDIS_DIAL_TIMEOUT": "2s",
				"REDIS_READ_TIMEOUT": "500ms",
			},
			want: defaultsWith(func(c *redis.Config) {
				c.PoolSize = 25
				c.DialTimeout = 2 * time.Second
				c.ReadTimeout = 500 * time.Millisecond
			}),
		},
		{
			name: "a TLS URL is accepted",
			env:  map[string]string{"REDIS_URL": "rediss://:" + password + "@cache.example.com:6380/0"},
			want: defaultsWith(func(c *redis.Config) {
				c.URL = config.NewSecret("rediss://:" + password + "@cache.example.com:6380/0")
			}),
		},
		{
			name:         "a missing URL is refused",
			wantProblems: []string{"REDIS_URL"},
		},
		{
			name:         "a URL of another scheme is refused",
			env:          map[string]string{"REDIS_URL": "http://:" + password + "@cache.example.com:6380"},
			wantProblems: []string{"REDIS_URL"},
		},
		{
			name:         "a URL that does not parse is refused without quoting it",
			env:          map[string]string{"REDIS_URL": "redis://:" + password + "@cache.example.com:port/0"},
			wantProblems: []string{"REDIS_URL"},
		},
		{
			name:         "a URL with a bad database number is refused",
			env:          map[string]string{"REDIS_URL": "redis://:" + password + "@cache.example.com:6380/first"},
			wantProblems: []string{"REDIS_URL"},
		},
		{
			name:         "a pool size over the most is refused",
			env:          map[string]string{"REDIS_URL": redisURL, "REDIS_POOL_SIZE": "10001"},
			wantProblems: []string{"REDIS_POOL_SIZE"},
		},
		{
			name: "a bad pool size and bad timeouts are reported together",
			env: map[string]string{
				"REDIS_URL":          redisURL,
				"REDIS_POOL_SIZE":    "0",
				"REDIS_DIAL_TIMEOUT": "soon",
				"REDIS_READ_TIMEOUT": "-1s",
			},
			wantProblems: []string{"REDIS_POOL_SIZE", "REDIS_DIAL_TIMEOUT", "REDIS_READ_TIMEOUT"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := redis.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

			if len(tc.wantProblems) > 0 {
				if err == nil {
					t.Fatalf("LoadConfig = nil error, want one naming %v", tc.wantProblems)
				}
				for _, key := range tc.wantProblems {
					if !strings.Contains(err.Error(), key) {
						t.Errorf("LoadConfig error = %q, want it to name %s", err, key)
					}
				}
				if strings.Contains(err.Error(), password) {
					t.Errorf("LoadConfig error = %q, want it without the URL's password", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadConfig = %v, want no error", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("LoadConfig = %+v, want %+v", got, tc.want)
			}
			if printed := fmt.Sprint(got); strings.Contains(printed, password) {
				t.Errorf("fmt.Sprint(LoadConfig) = %q, want it without the URL's password", printed)
			}
		})
	}
}
