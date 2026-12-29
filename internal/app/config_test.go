package app_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/app"
	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
)

const (
	// jwtSecret is a JWT secret of the 32 bytes the account module requires at least.
	jwtSecret = "0123456789abcdef0123456789abcdef"
	// providerKey and webhookSecret are what the store and its payment provider share.
	providerKey   = "test-provider-key"
	webhookSecret = "test-webhook-secret"
)

// LoadConfig reads the platform's settings, those of the platform packages that read their own and every
// module's from one source, and reports the problems of all of them in one error, the development secrets in
// production among them: the values .env.example publishes, whatever that file says.
func TestLoadConfig(t *testing.T) {
	tCases := []struct {
		name         string
		env          map[string]string
		wantProblems []string // the keys the error must name; none means no error
	}{
		{
			name: "valid settings give the platform's, the packages' and the modules' configuration",
			env: map[string]string{
				"DATABASE_URL":              "postgres://x",
				"REDIS_URL":                 "redis://x",
				"RATE_LIMIT_LOGIN":          "5/s",
				"MAIL_SMTP_ADDR":            "mail:25",
				"ARTICLE_MAX_PAGE_SIZE":     "50",
				"ACCOUNT_JWT_SECRET":        jwtSecret,
				"ACCOUNT_ACCESS_TTL":        "5m",
				"CATALOG_CURRENCY":          "IDR",
				"VOUCHER_MAX_PAGE_SIZE":     "50",
				"OUTBOX_BATCH_SIZE":         "10",
				"STREAM_CONCURRENCY":        "2",
				"LEASE_TTL":                 "1m",
				"IDEMPOTENCY_TTL":           "1h",
				"ORDER_PAYMENT_WINDOW":      "30m",
				"PAYMENT_PROVIDER_API_KEY":  providerKey,
				"PAYMENT_WEBHOOK_SECRET":    webhookSecret,
				"PAYMENT_WEBHOOK_TOLERANCE": "1m",
			},
		},
		{
			name: "problems of the platform, the packages and the modules are reported together",
			env: map[string]string{
				"RATE_LIMIT_LOGIN":      "10/day",
				"MAIL_FROM":             "nobody",
				"ARTICLE_MAX_PAGE_SIZE": "0",
				"CATALOG_CURRENCY":      "rupiah",
				"VOUCHER_MAX_PAGE_SIZE": "0",
				"OUTBOX_BATCH_SIZE":     "0",
				"STREAM_CONCURRENCY":    "0",
				"LEASE_TTL":             "0s",
				"IDEMPOTENCY_TTL":       "0s",
				"ORDER_PAYMENT_WINDOW":  "1s",
				"PAYMENT_CALL_TIMEOUT":  "0s",
			},
			wantProblems: []string{
				"DATABASE_URL",
				"REDIS_URL",
				"RATE_LIMIT_LOGIN",
				"MAIL_FROM",
				"ARTICLE_MAX_PAGE_SIZE",
				"ACCOUNT_JWT_SECRET",
				"CATALOG_CURRENCY",
				"VOUCHER_MAX_PAGE_SIZE",
				"OUTBOX_BATCH_SIZE",
				"STREAM_CONCURRENCY",
				"LEASE_TTL",
				"IDEMPOTENCY_TTL",
				"ORDER_PAYMENT_WINDOW",
				"PAYMENT_PROVIDER_API_KEY",
				"PAYMENT_WEBHOOK_SECRET",
				"PAYMENT_CALL_TIMEOUT",
			},
		},
		{
			name: "the development secrets are those .env.example publishes",
			env: map[string]string{
				"APP_ENV":                   "production",
				"DATABASE_URL":              "postgres://x",
				"REDIS_URL":                 "redis://x",
				"HTTP_CORS_ALLOWED_ORIGINS": "https://store.example.com",
				"ACCOUNT_JWT_SECRET":        envExampleValue(t, "ACCOUNT_JWT_SECRET"),
				"PAYMENT_PROVIDER_API_KEY":  envExampleValue(t, "PAYMENT_PROVIDER_API_KEY"),
				"PAYMENT_WEBHOOK_SECRET":    envExampleValue(t, "PAYMENT_WEBHOOK_SECRET"),
			},
			wantProblems: []string{
				"ACCOUNT_JWT_SECRET: must not be the development value in production",
				"PAYMENT_PROVIDER_API_KEY: must not be the development value in production",
				"PAYMENT_WEBHOOK_SECRET: must not be the development value in production",
			},
		},
		{
			name: "the development JWT secret in production is reported with the other problems",
			env: map[string]string{
				"APP_ENV":            "production",
				"MAIL_FROM":          "nobody",
				"ACCOUNT_JWT_SECRET": envExampleValue(t, "ACCOUNT_JWT_SECRET"),
			},
			wantProblems: []string{"DATABASE_URL", "REDIS_URL", "MAIL_FROM", "ACCOUNT_JWT_SECRET"},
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
			if got.Platform.Database.URL.Reveal() != "postgres://x" || got.Redis.URL.Reveal() != "redis://x" ||
				got.Mail.Addr != "mail:25" || got.Article.MaxPageSize != 50 || got.Account.AccessTTL != 5*time.Minute {
				t.Errorf("LoadConfig = database URL %q, Redis URL %q, mail %q, article max page size %d, access TTL %v; "+
					"want %q, %q, %q, 50, 5m", got.Platform.Database.URL.Reveal(), got.Redis.URL.Reveal(), got.Mail.Addr,
					got.Article.MaxPageSize, got.Account.AccessTTL, "postgres://x", "redis://x", "mail:25")
			}
			if got.Catalog.Currency != "IDR" || got.Voucher.MaxPageSize != 50 {
				t.Errorf("LoadConfig = catalog currency %q, voucher max page size %d, want IDR, 50",
					got.Catalog.Currency, got.Voucher.MaxPageSize)
			}
			if got.Outbox.BatchSize != 10 || got.Stream.Concurrency != 2 || got.Lease.TTL != time.Minute ||
				got.Idempotency.TTL != time.Hour || got.Order.PaymentWindow != 30*time.Minute {
				t.Errorf("LoadConfig = outbox batch size %d, stream concurrency %d, lease TTL %v, idempotency TTL %v, "+
					"payment window %v; want 10, 2, 1m, 1h, 30m", got.Outbox.BatchSize, got.Stream.Concurrency,
					got.Lease.TTL, got.Idempotency.TTL, got.Order.PaymentWindow)
			}
			if got.Payment.WebhookTolerance != time.Minute {
				t.Errorf("LoadConfig = webhook tolerance %v, want 1m", got.Payment.WebhookTolerance)
			}
			wantLimits := ratelimit.Config{
				Public: ratelimit.Limit{
					Rate:   120,
					Period: time.Minute,
				},
				Login: ratelimit.Limit{
					Rate:   5,
					Period: time.Second,
				},
				Checkout: ratelimit.Limit{
					Rate:   10,
					Period: time.Minute,
				},
				Payment: ratelimit.Limit{
					Rate:   10,
					Period: time.Minute,
				},
			}
			if got.RateLimit != wantLimits {
				t.Errorf("LoadConfig = rate limits %+v, want %+v", got.RateLimit, wantLimits)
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
