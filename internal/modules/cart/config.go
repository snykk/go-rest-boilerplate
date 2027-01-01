package cart

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds the cart module's own settings, read from CART_* variables.
type Config struct {
	// TTL is how long a cart is kept after its last change.
	TTL time.Duration
}

// LoadConfig reads CART_TTL (default 720h, 30 days) from source. It reports a value that is not a positive duration.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{TTL: reader.Duration("CART_TTL", 720*time.Hour)}
	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
