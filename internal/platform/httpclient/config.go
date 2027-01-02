package httpclient

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds a Client's settings, read from variables that share a prefix, such as PAYMENT_TIMEOUT.
type Config struct {
	// Timeout bounds each attempt of a call: connecting, any redirects and reading the response's body.
	Timeout time.Duration
	// Retries is the most times a call the caller marks idempotent is sent again.
	Retries int
	// Backoff is the shortest wait before the first retry. The shortest wait doubles for each retry after it.
	Backoff time.Duration
}

// LoadConfig reads <prefix>TIMEOUT (default 5s), <prefix>RETRIES (2, an integer of 0 or more) and <prefix>BACKOFF
// (200ms) from source: the prefix PAYMENT_ reads PAYMENT_TIMEOUT, PAYMENT_RETRIES and PAYMENT_BACKOFF. It reports
// every invalid setting in one error.
func LoadConfig(source config.Source, prefix string) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		Timeout: reader.Duration(prefix+"TIMEOUT", 5*time.Second),
		Retries: int(reader.NonNegativeInt(prefix+"RETRIES", 2)),
		Backoff: reader.Duration(prefix+"BACKOFF", 200*time.Millisecond),
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
