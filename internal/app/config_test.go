package app_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/app"
)

// jwtSecret is a JWT secret of the 32 bytes the identity module requires at least.
const jwtSecret = "0123456789abcdef0123456789abcdef"

// LoadConfig reads the platform's settings, the leases', the mailer's and every module's from one source, and reports
// the problems of all of them in one error, the development JWT secret in production among them: the value
// .env.example publishes, whatever that file says.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		wantProblems []string // the keys the error must name; none means no error
	}{
		{
			name: "valid settings give the platform's, the packages' and the modules' configuration",
			env: map[string]string{
				"DATABASE_URL":          "postgres://x",
				"LEASE_TTL":             "1m",
				"MAIL_SMTP_ADDR":        "mail:25",
				"ARTICLE_MAX_PAGE_SIZE": "50",
				"IDENTITY_JWT_SECRET":   jwtSecret,
				"IDENTITY_ACCESS_TTL":   "5m",
				"COMMENT_MAX_PAGE_SIZE": "30",
			},
		},
		{
			name: "problems of the platform, the packages and the modules are reported together",
			env: map[string]string{
				"ARTICLE_MAX_PAGE_SIZE": "0",
				"LEASE_TTL":             "0s",
				"MAIL_FROM":             "nobody",
				"COMMENT_MAX_PAGE_SIZE": "0",
			},
			wantProblems: []string{
				"DATABASE_URL",
				"LEASE_TTL",
				"MAIL_FROM",
				"ARTICLE_MAX_PAGE_SIZE",
				"IDENTITY_JWT_SECRET",
				"COMMENT_MAX_PAGE_SIZE",
			},
		},
		{
			name: "the development secret is the one .env.example publishes",
			env: map[string]string{
				"APP_ENV":                   "production",
				"DATABASE_URL":              "postgres://x",
				"HTTP_CORS_ALLOWED_ORIGINS": "https://blog.example.com",
				"IDENTITY_JWT_SECRET":       envExampleValue(t, "IDENTITY_JWT_SECRET"),
			},
			wantProblems: []string{"IDENTITY_JWT_SECRET: must not be the development value in production"},
		},
		{
			name: "the development JWT secret in production is reported with the other problems",
			env: map[string]string{
				"APP_ENV":             "production",
				"MAIL_FROM":           "nobody",
				"IDENTITY_JWT_SECRET": envExampleValue(t, "IDENTITY_JWT_SECRET"),
			},
			wantProblems: []string{"DATABASE_URL", "MAIL_FROM", "IDENTITY_JWT_SECRET"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := app.LoadConfig(env(tc.env))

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
			if got.Platform.Database.URL.Reveal() != "postgres://x" || got.Mail.Addr != "mail:25" ||
				got.Article.MaxPageSize != 50 || got.Identity.AccessTTL != 5*time.Minute ||
				got.Comment.MaxPageSize != 30 || got.Lease.TTL != time.Minute {
				t.Errorf("LoadConfig = URL %q, mail %q, max pages %d and %d, access TTL %v, lease TTL %v; "+
					"want %q, %q, 50 and 30, 5m, 1m",
					got.Platform.Database.URL.Reveal(), got.Mail.Addr, got.Article.MaxPageSize, got.Comment.MaxPageSize,
					got.Identity.AccessTTL, got.Lease.TTL, "postgres://x", "mail:25")
			}
		})
	}
}

// envExampleValue returns the value .env.example, at the repository's root, sets for the variable key. It fails
// t when the file cannot be read or sets no such variable.
func envExampleValue(t *testing.T, key string) string {
	t.Helper()
	content, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatalf("ReadFile(.env.example) = %v, want nil", err)
	}
	for line := range strings.Lines(string(content)) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), key+"="); ok {
			return value
		}
	}
	t.Fatalf(".env.example sets %s = none, want a value", key)
	return ""
}
