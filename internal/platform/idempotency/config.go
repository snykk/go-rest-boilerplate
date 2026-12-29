package idempotency

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// minLockTTL leaves a request the time to answer before a repeat of its key may run again.
const minLockTTL = time.Second

// Config holds the lifetimes of the idempotency records, read from IDEMPOTENCY_* variables.
type Config struct {
	// TTL is how long a finished request's response is kept and replayed to repeats of its key.
	TTL time.Duration
	// LockTTL is how long the record of a request still running holds its key. A request that crashed holds the
	// key until then; a repeat after that runs again.
	LockTTL time.Duration
}

// LoadConfig reads IDEMPOTENCY_TTL (default 24h) and IDEMPOTENCY_LOCK_TTL (30s) from source. It reports every
// invalid setting in one error: the lock TTL must be at least a second, and the TTL longer than the lock TTL.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		TTL:     reader.Duration("IDEMPOTENCY_TTL", 24*time.Hour),
		LockTTL: reader.Duration("IDEMPOTENCY_LOCK_TTL", 30*time.Second),
	}
	if settings.LockTTL < minLockTTL {
		reader.Fail("IDEMPOTENCY_LOCK_TTL", "must be at least "+minLockTTL.String())
	}
	if settings.LockTTL >= settings.TTL {
		reader.Fail("IDEMPOTENCY_LOCK_TTL", "must be shorter than IDEMPOTENCY_TTL")
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
