package outbox

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds a Relay's settings, read from OUTBOX_* variables.
type Config struct {
	// PollInterval is how often Run publishes a batch of waiting rows.
	PollInterval time.Duration
	// BatchSize is the most rows one batch claims and publishes.
	BatchSize int
	// Retention is how long a sent row is kept, from the time it was sent, before Run purges it.
	Retention time.Duration
}

// LoadConfig reads OUTBOX_POLL_INTERVAL (default 1s), OUTBOX_BATCH_SIZE (100) and OUTBOX_RETENTION (168h) from
// source. It reports every invalid setting in one error: each must be positive.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		PollInterval: reader.Duration("OUTBOX_POLL_INTERVAL", time.Second),
		BatchSize:    int(reader.PositiveInt("OUTBOX_BATCH_SIZE", 100)),
		Retention:    reader.Duration("OUTBOX_RETENTION", 168*time.Hour),
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
