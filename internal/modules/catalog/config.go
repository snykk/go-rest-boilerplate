package catalog

import (
	"regexp"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds the catalog module's own settings, read from CATALOG_* variables.
type Config struct {
	// Currency is the ISO 4217 code of the store's one currency; every price is in its minor unit.
	Currency string
	// CacheTTL is how long a cached product or first page of a category lives.
	CacheTTL time.Duration
	// DefaultPageSize is the number of products a list returns when the request asks for none.
	DefaultPageSize int
	// MaxPageSize is the most products a list returns.
	MaxPageSize int
}

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// LoadConfig reads CATALOG_CURRENCY (default USD), CATALOG_CACHE_TTL (default 60s), CATALOG_DEFAULT_PAGE_SIZE (default
// 20) and CATALOG_MAX_PAGE_SIZE (default 100) from source. It reports a currency that is not three capital letters, a
// time to live under a millisecond, a page size that is not a positive integer, and a default page size above the
// maximum, all in one error.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		Currency:        reader.String("CATALOG_CURRENCY", "USD"),
		CacheTTL:        reader.Duration("CATALOG_CACHE_TTL", time.Minute),
		DefaultPageSize: int(reader.PositiveInt("CATALOG_DEFAULT_PAGE_SIZE", 20)),
		MaxPageSize:     int(reader.PositiveInt("CATALOG_MAX_PAGE_SIZE", 100)),
	}
	if !currencyPattern.MatchString(settings.Currency) {
		reader.Fail("CATALOG_CURRENCY", "must be an ISO 4217 code of three capital letters")
	}
	if settings.CacheTTL > 0 && settings.CacheTTL < time.Millisecond {
		reader.Fail("CATALOG_CACHE_TTL", "must be at least 1ms")
	}
	if settings.DefaultPageSize > settings.MaxPageSize {
		reader.Fail("CATALOG_DEFAULT_PAGE_SIZE", "must not exceed CATALOG_MAX_PAGE_SIZE")
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}
