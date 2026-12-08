package redis

import (
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// MaxPoolSize is the largest pool LoadConfig accepts: the client reserves room for the whole pool when it opens.
const MaxPoolSize = 10000

// Config holds the Redis client's settings, read from REDIS_* variables.
type Config struct {
	// URL is the server as a redis://, rediss:// (TLS) or unix:// URL, with an optional user, password and
	// database number, such as redis://:password@localhost:6379/0. It never prints: fmt, log/slog and JSON show
	// it as [REDACTED].
	URL config.Secret
	// PoolSize is the most connections the client holds open at once, at most MaxPoolSize.
	PoolSize int
	// DialTimeout bounds opening a connection.
	DialTimeout time.Duration
	// ReadTimeout bounds the wait for a command's reply, and the writing of the command.
	ReadTimeout time.Duration
}

// LoadConfig reads REDIS_URL (required), REDIS_POOL_SIZE (default 10), REDIS_DIAL_TIMEOUT (5s) and
// REDIS_READ_TIMEOUT (3s) from source. It reports every invalid or missing setting in one error, including a URL
// that is not a valid redis://, rediss:// or unix:// URL and a pool size over MaxPoolSize; the error never quotes
// the URL.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		URL:         config.NewSecret(reader.Required("REDIS_URL")),
		PoolSize:    int(reader.PositiveInt("REDIS_POOL_SIZE", 10)),
		DialTimeout: reader.Duration("REDIS_DIAL_TIMEOUT", 5*time.Second),
		ReadTimeout: reader.Duration("REDIS_READ_TIMEOUT", 3*time.Second),
	}
	if url := settings.URL.Reveal(); url != "" {
		if _, err := goredis.ParseURL(url); err != nil {
			reader.Fail("REDIS_URL", "must be a redis://, rediss:// or unix:// URL such as redis://localhost:6379/0")
		}
	}
	if settings.PoolSize > MaxPoolSize {
		reader.Fail("REDIS_POOL_SIZE", "must be at most "+strconv.Itoa(MaxPoolSize))
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
