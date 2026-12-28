package fakepay

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds the provider's settings, read from FAKEPAY_* variables.
type Config struct {
	// Addr is where cmd/fakepay listens.
	Addr string
	// PublicURL is where a client reaches the provider, the base of the confirm_url of its intents.
	PublicURL string
	// APIKey is the bearer token of the merchant's calls.
	APIKey config.Secret
	// WebhookURL receives the webhooks, signed with WebhookSecret.
	WebhookURL    string
	WebhookSecret config.Secret
	// WebhookDelay is how long the webhook of tok_delayed waits.
	WebhookDelay time.Duration
	// DuplicateWebhooks sends each webhook twice, as a real provider sometimes does.
	DuplicateWebhooks bool
}

// LoadConfig reads FAKEPAY_ADDR (default :8090), FAKEPAY_PUBLIC_URL (http://localhost:8090), FAKEPAY_API_KEY
// (required), FAKEPAY_WEBHOOK_URL (http://localhost:8080/v1/payments/webhook), FAKEPAY_WEBHOOK_SECRET (required),
// FAKEPAY_WEBHOOK_DELAY (60s) and FAKEPAY_DUPLICATE_WEBHOOKS (false) from source. It reports every invalid or missing
// setting in one error.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		Addr:              reader.String("FAKEPAY_ADDR", ":8090"),
		PublicURL:         reader.URL("FAKEPAY_PUBLIC_URL"),
		APIKey:            config.NewSecret(reader.Required("FAKEPAY_API_KEY")),
		WebhookURL:        reader.URL("FAKEPAY_WEBHOOK_URL"),
		WebhookSecret:     config.NewSecret(reader.Required("FAKEPAY_WEBHOOK_SECRET")),
		WebhookDelay:      reader.Duration("FAKEPAY_WEBHOOK_DELAY", time.Minute),
		DuplicateWebhooks: reader.Bool("FAKEPAY_DUPLICATE_WEBHOOKS", false),
	}
	if err := reader.Err(); err != nil {
		return Config{}, err
	}

	if settings.PublicURL == "" {
		settings.PublicURL = "http://localhost:8090"
	}
	if settings.WebhookURL == "" {
		settings.WebhookURL = "http://localhost:8080/v1/payments/webhook"
	}
	return settings, nil
}
