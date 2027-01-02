package lease

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// minTTL leaves a holder, which renews at a fraction of the TTL, the time to reach the database.
const minTTL = time.Second

// Config holds the settings of the leases, read from LEASE_* variables.
type Config struct {
	// TTL is how long a lease lasts after its holder last acquired it. A holder that stops, such as a replica that
	// crashed, keeps its leases until then; another holder takes them over after it.
	TTL time.Duration
}

// LoadConfig reads LEASE_TTL (default 30s) from source. It reports a TTL that is not a duration of at least a
// second in an error naming the setting.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		TTL: reader.Duration("LEASE_TTL", 30*time.Second),
	}
	if settings.TTL < minTTL {
		reader.Fail("LEASE_TTL", "must be at least "+minTTL.String())
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
