package payment

import (
	"errors"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpclient"
)

// Config holds the payment module's own settings, read from PAYMENT_* variables.
type Config struct {
	// ProviderURL is the base URL of the payment provider's API, which takes ProviderAPIKey as a bearer token.
	ProviderURL    string
	ProviderAPIKey config.Secret
	// Call bounds the calls to the provider. Its Timeout covers a call with its retries.
	Call httpclient.Config
	// WebhookSecret verifies the provider's webhooks, and WebhookTolerance is how far the time one was signed at may be
	// from now.
	WebhookSecret    config.Secret
	WebhookTolerance time.Duration
	// ReconcileAfter is how long the provider has to say what became of a payment before the module asks.
	ReconcileAfter time.Duration
}

// LoadConfig reads PAYMENT_PROVIDER_URL (default http://localhost:8090), PAYMENT_PROVIDER_API_KEY (required),
// PAYMENT_CALL_TIMEOUT (5s), PAYMENT_CALL_RETRIES (2), PAYMENT_CALL_BACKOFF (200ms), PAYMENT_WEBHOOK_SECRET (required),
// PAYMENT_WEBHOOK_TOLERANCE (5m) and PAYMENT_RECONCILE_AFTER (2m) from source. It reports every invalid or missing
// setting in one error.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	call, callErr := httpclient.LoadConfig(source, "PAYMENT_CALL_")
	settings := Config{
		ProviderURL:      reader.URL("PAYMENT_PROVIDER_URL"),
		ProviderAPIKey:   config.NewSecret(reader.Required("PAYMENT_PROVIDER_API_KEY")),
		Call:             call,
		WebhookSecret:    config.NewSecret(reader.Required("PAYMENT_WEBHOOK_SECRET")),
		WebhookTolerance: reader.Duration("PAYMENT_WEBHOOK_TOLERANCE", 5*time.Minute),
		ReconcileAfter:   reader.Duration("PAYMENT_RECONCILE_AFTER", 2*time.Minute),
	}
	if err := errors.Join(reader.Err(), callErr); err != nil {
		return Config{}, err
	}

	if settings.ProviderURL == "" {
		settings.ProviderURL = "http://localhost:8090"
	}
	return settings, nil
}
