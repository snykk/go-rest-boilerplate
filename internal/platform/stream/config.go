package stream

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds the settings of a Publisher and of the Consumers, read from STREAM_* variables.
type Config struct {
	// MaxLen is about how many entries a Publisher keeps in a stream.
	MaxLen int64
	// ClaimIdle is how long an entry stays pending after its last delivery before a consumer of its group claims
	// it again.
	ClaimIdle time.Duration
	// MaxDeliveries is the most times a Consumer hands an entry to its handler.
	MaxDeliveries int64
	// Concurrency is the most records one Consumer handles at once.
	Concurrency int
	// HandlerTimeout bounds one handler call. It is shorter than ClaimIdle, so an entry is not claimed again while
	// its handler runs.
	HandlerTimeout time.Duration
}

// LoadConfig reads STREAM_MAX_LEN (default 100000), STREAM_CLAIM_IDLE (30s), STREAM_MAX_DELIVERIES (5),
// STREAM_CONCURRENCY (4) and STREAM_HANDLER_TIMEOUT (10s) from source. It reports every invalid setting in one
// error: each must be positive, and the handler timeout shorter than the claim idle time.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		MaxLen:         reader.PositiveInt("STREAM_MAX_LEN", 100000),
		ClaimIdle:      reader.Duration("STREAM_CLAIM_IDLE", 30*time.Second),
		MaxDeliveries:  reader.PositiveInt("STREAM_MAX_DELIVERIES", 5),
		Concurrency:    int(reader.PositiveInt("STREAM_CONCURRENCY", 4)),
		HandlerTimeout: reader.Duration("STREAM_HANDLER_TIMEOUT", 10*time.Second),
	}
	if settings.HandlerTimeout >= settings.ClaimIdle {
		reader.Fail("STREAM_HANDLER_TIMEOUT", "must be shorter than STREAM_CLAIM_IDLE")
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
