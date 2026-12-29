package account_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
	"github.com/snykk/go-rest-boilerplate/internal/platform/auth/jwt"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// secret is a JWT secret of exactly 32 bytes, the shortest LoadConfig accepts.
const secret = "0123456789abcdef0123456789abcdef"

// configFixture is the configuration LoadConfig reads from secret and the defaults.
func configFixture() account.Config {
	return account.Config{
		JWTSecret:         config.NewSecret(secret),
		JWTIssuer:         "go-rest-boilerplate",
		JWTAudience:       "go-rest-boilerplate",
		AccessTTL:         15 * time.Minute,
		RefreshTTL:        720 * time.Hour,
		RefreshReuseGrace: 10 * time.Second,
		CodeTTL:           10 * time.Minute,
		CodeAttempts:      5,
		ResetTTL:          30 * time.Minute,
		ResendCooldown:    time.Minute,
		BcryptCost:        12,
		LoginAttempts:     5,
		Lockout:           15 * time.Minute,
	}
}

// configWith is configFixture with one change made to it.
func configWith(change func(c *account.Config)) account.Config {
	c := configFixture()
	change(&c)
	return c
}

// LoadConfig reads the account settings from ACCOUNT_* variables, with defaults for all but the secret. It
// requires a JWT secret of at least 32 bytes, a bcrypt cost from 10 to 14, lifetimes of at least a minute and a
// resend cooldown shorter than the code and reset lifetimes, and reports every problem in one error.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		want         account.Config
		wantProblems []string // the keys the error must name; none means no error
	}{
		{
			name: "a secret alone gives the defaults",
			env:  map[string]string{"ACCOUNT_JWT_SECRET": secret},
			want: configFixture(),
		},
		{
			name: "set values are used",
			env: map[string]string{
				"ACCOUNT_JWT_SECRET":          secret + "-longer",
				"ACCOUNT_JWT_ISSUER":          "store",
				"ACCOUNT_JWT_AUDIENCE":        "store-api",
				"ACCOUNT_ACCESS_TTL":          "5m",
				"ACCOUNT_REFRESH_TTL":         "24h",
				"ACCOUNT_REFRESH_REUSE_GRACE": "3s",
				"ACCOUNT_CODE_TTL":            "1m",
				"ACCOUNT_CODE_ATTEMPTS":       "3",
				"ACCOUNT_RESET_TTL":           "1h",
				"ACCOUNT_RESEND_COOLDOWN":     "30s",
				"ACCOUNT_BCRYPT_COST":         "10",
				"ACCOUNT_LOGIN_ATTEMPTS":      "10",
				"ACCOUNT_LOCKOUT":             "1h",
			},
			want: account.Config{
				JWTSecret:         config.NewSecret(secret + "-longer"),
				JWTIssuer:         "store",
				JWTAudience:       "store-api",
				AccessTTL:         5 * time.Minute,
				RefreshTTL:        24 * time.Hour,
				RefreshReuseGrace: 3 * time.Second,
				CodeTTL:           time.Minute,
				CodeAttempts:      3,
				ResetTTL:          time.Hour,
				ResendCooldown:    30 * time.Second,
				BcryptCost:        10,
				LoginAttempts:     10,
				Lockout:           time.Hour,
			},
		},
		{name: "a missing secret is refused", wantProblems: []string{"ACCOUNT_JWT_SECRET"}},
		{
			name:         "a 31-byte secret and a bcrypt cost of 9 are reported together",
			env:          map[string]string{"ACCOUNT_JWT_SECRET": secret[:31], "ACCOUNT_BCRYPT_COST": "9"},
			wantProblems: []string{"ACCOUNT_JWT_SECRET", "ACCOUNT_BCRYPT_COST"},
		},
		{
			name:         "a bcrypt cost above 14 is refused",
			env:          map[string]string{"ACCOUNT_JWT_SECRET": secret, "ACCOUNT_BCRYPT_COST": "15"},
			wantProblems: []string{"ACCOUNT_BCRYPT_COST"},
		},
		{
			name: "lifetimes under a minute are refused",
			env: map[string]string{
				"ACCOUNT_JWT_SECRET":  secret,
				"ACCOUNT_ACCESS_TTL":  "59s",
				"ACCOUNT_REFRESH_TTL": "30s",
				"ACCOUNT_CODE_TTL":    "10s",
				"ACCOUNT_RESET_TTL":   "1s",
			},
			wantProblems: []string{
				"ACCOUNT_ACCESS_TTL",
				"ACCOUNT_REFRESH_TTL",
				"ACCOUNT_CODE_TTL",
				"ACCOUNT_RESET_TTL",
			},
		},
		{
			name: "counts and durations that are not positive are refused",
			env: map[string]string{
				"ACCOUNT_JWT_SECRET":          secret,
				"ACCOUNT_CODE_ATTEMPTS":       "0",
				"ACCOUNT_LOGIN_ATTEMPTS":      "many",
				"ACCOUNT_REFRESH_REUSE_GRACE": "0s",
				"ACCOUNT_LOCKOUT":             "-1m",
				"ACCOUNT_RESEND_COOLDOWN":     "0s",
			},
			wantProblems: []string{
				"ACCOUNT_CODE_ATTEMPTS",
				"ACCOUNT_LOGIN_ATTEMPTS",
				"ACCOUNT_REFRESH_REUSE_GRACE",
				"ACCOUNT_LOCKOUT",
				"ACCOUNT_RESEND_COOLDOWN",
			},
		},
		{
			name: "a resend cooldown as long as the code lifetime is refused",
			env: map[string]string{
				"ACCOUNT_JWT_SECRET":      secret,
				"ACCOUNT_CODE_TTL":        "10m",
				"ACCOUNT_RESEND_COOLDOWN": "10m",
			},
			wantProblems: []string{"ACCOUNT_RESEND_COOLDOWN"},
		},
		{
			name: "a resend cooldown as long as the reset lifetime is refused",
			env: map[string]string{
				"ACCOUNT_JWT_SECRET":      secret,
				"ACCOUNT_CODE_TTL":        "1h",
				"ACCOUNT_RESET_TTL":       "30m",
				"ACCOUNT_RESEND_COOLDOWN": "30m",
			},
			wantProblems: []string{"ACCOUNT_RESEND_COOLDOWN"},
		},
		{
			name: "a shorter cooldown is accepted",
			env:  map[string]string{"ACCOUNT_JWT_SECRET": secret, "ACCOUNT_RESEND_COOLDOWN": "9m59s"},
			want: configWith(func(c *account.Config) { c.ResendCooldown = 9*time.Minute + 59*time.Second }),
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := account.LoadConfig(func(key string) (string, bool) { value, ok := tc.env[key]; return value, ok })

			if len(tc.wantProblems) > 0 {
				for _, key := range tc.wantProblems {
					if err == nil || !strings.Contains(err.Error(), key) {
						t.Errorf("LoadConfig = %v, want an error naming %s", err, key)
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

// JWT returns the settings the access token's issuer and verifier share: the secret, issuer and audience, the
// access token's lifetime, and a leeway of 10 seconds for clock drift between replicas.
func TestConfigJWT(t *testing.T) {
	want := jwt.Config{
		Secret:   config.NewSecret(secret),
		Issuer:   "go-rest-boilerplate",
		Audience: "go-rest-boilerplate",
		TTL:      15 * time.Minute,
		Leeway:   10 * time.Second,
	}

	got := configFixture().JWT()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("JWT = %+v, want %+v", got, want)
	}
}
